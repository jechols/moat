package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"moat/models"
)

// --- Configuration ---
func getPort() string {
	if port := os.Getenv("MOAT_PORT"); port != "" {
		if !strings.HasPrefix(port, ":") {
			return ":" + port
		}
		return port
	}
	if port := os.Getenv("PORT"); port != "" {
		if !strings.HasPrefix(port, ":") {
			return ":" + port
		}
		return port
	}
	return ":8080"
}

// --- Data Models (simplified; schema-faithful ones live in models/) ---

// --- In-Memory Store ---

var (
	// personStore holds each seeded person's record, without its works,
	// which are in workStore (works.go). storeMutex guards both.
	personStore = make(map[string]*models.Record)
	storeMutex  sync.RWMutex

	// Version is injected at build time
	Version = "dev"
)

type seed struct {
	orcid, given, family, bio string
}

// seedPeople are the demo people: the only ORCID iDs that /record, /person and
// friends know, and the people the login page offers, in this order.
var seedPeople = []seed{
	{"0000-0001-2345-6789", "Sofia", "Garcia", "Sofia Garcia is a researcher in the field of Computer Science."},
	{"0000-0002-1001-2002", "John", "Smith", "John Smith studies Physics."},
	{"0000-0003-3003-4004", "Wei", "Chen", "Wei Chen is a Biologist."},
	{"0000-0004-5005-6006", "Priya", "Patel", "Priya Patel works in Chemistry."},
	{"0000-0005-7007-8008", "Ahmed", "Al-Fayed", "Ahmed Al-Fayed is a Mathematician."},
	{"0000-0006-9009-0000", "Elena", "Popov", "Elena Popov researches History."},
}

func init() {
	for _, p := range seedPeople {
		personStore[p.orcid] = createMockRecord(p.orcid, p.given, p.family, p.bio)
	}
	seedWorkStore()
}

// --- Handlers ---

func main() {
	// Configure structured logger with Debug level
	opts := &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, opts))
	slog.SetDefault(logger)

	if orcid := os.Getenv(autoLoginEnv); orcid != "" {
		if _, ok := seedPerson(orcid); !ok {
			slog.Error(autoLoginEnv+" must be one of the seeded ORCID iDs", "value", orcid)
			os.Exit(1)
		}
		fmt.Printf("%s is set: /oauth/authorize signs in as %s without a login page\n", autoLoginEnv, orcid)
	}

	handler := setupRouter()

	port := getPort()
	fmt.Printf("ORCID v3 Mock Service running on %s (Version: %s)\n", port, Version)
	fmt.Printf("Try: curl -X POST http://localhost%s/oauth/token -d 'client_id=APP-123&grant_type=client_credentials'\n", port)
	if err := http.ListenAndServe(port, handler); err != nil {
		slog.Error("Unable to start MOAT", "error", err)
	}
}

func setupRouter() http.Handler {
	mux := http.NewServeMux()

	// 1. OAuth Token Endpoint
	mux.HandleFunc("POST /oauth/token", handleToken)
	mux.HandleFunc("GET /oauth/authorize", handleAuthorize)
	mux.HandleFunc("POST /oauth/revoke", handleRevoke)

	// 2. Record Retrieval (Public & Member)
	mux.HandleFunc("GET /v3.0/{orcid}/record", handleGetRecord)
	mux.HandleFunc("GET /v3.0/{orcid}/person", handleGetPerson)

	// 3. Works (GET, POST, PUT, DELETE)
	mux.HandleFunc("GET /v3.0/{orcid}/works", handleGetWorks)
	mux.HandleFunc("GET /v3.0/{orcid}/work/{putCode}", handleGetWork)
	mux.HandleFunc("POST /v3.0/{orcid}/work", handlePostWork)
	mux.HandleFunc("PUT /v3.0/{orcid}/work/{putCode}", handlePutWork)
	mux.HandleFunc("DELETE /v3.0/{orcid}/work/{putCode}", handleDeleteWork)

	// 4. Employment (GET, POST, PUT, DELETE)
	mux.HandleFunc("GET /v3.0/{orcid}/employments", handleGetEmployments)
	mux.HandleFunc("GET /v3.0/{orcid}/employment/{putCode}", handleGetEmployment)
	mux.HandleFunc("POST /v3.0/{orcid}/employment", handlePostEmployment)
	mux.HandleFunc("PUT /v3.0/{orcid}/employment/{putCode}", handlePutEmployment)
	mux.HandleFunc("DELETE /v3.0/{orcid}/employment/{putCode}", handleDeleteActivity)

	// 5. Search
	mux.HandleFunc("GET /v3.0/search", handleSearch)

	// Middleware for logging and content type
	return middleware(mux)
}

func middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Try to extract handler name if next is a ServeMux
		handlerName := "unknown"
		if mux, ok := next.(*http.ServeMux); ok {
			if h, pattern := mux.Handler(r); pattern != "" {
				name := runtime.FuncForPC(reflect.ValueOf(h).Pointer()).Name()
				if idx := strings.LastIndex(name, "."); idx != -1 {
					name = name[idx+1:]
				}
				handlerName = name
			}
		}

		// Prepare body for logging
		var bodyLog string
		if r.Body != nil {
			bodyBytes, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
			if len(bodyBytes) > 0 {
				bodyLog = string(bodyBytes)
			}
		}

		slog.Debug("Handling request",
			"handler-name", handlerName,
			"headers", r.Header,
			"body", bodyLog,
		)

		// We do NOT set default Content-Type here anymore, because it depends on the endpoint and accept header.
		// However, we can set a safe default like JSON if we want, but writeResponse will override it.
		w.Header().Set("Access-Control-Allow-Origin", "*")

		rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)

		slog.Info("Request processed",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rw.status,
			"duration", time.Since(start),
		)
	})
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

// writeResponse writes data with status 200 OK; see writeResponseStatus.
func writeResponse(w http.ResponseWriter, r *http.Request, data interface{}) {
	writeResponseStatus(w, r, http.StatusOK, data)
}

// writeResponseStatus handles content negotiation: paths under /v3.0/ return
// XML unless the Accept header prefers JSON, and all other paths return JSON.
func writeResponseStatus(w http.ResponseWriter, r *http.Request, status int, data interface{}) {
	useXML := strings.HasPrefix(r.URL.Path, "/v3.0/") && !wantsJSON(r.Header.Get("Accept"))

	if useXML {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(status)
		w.Write([]byte(xml.Header))
		if err := xml.NewEncoder(w).Encode(data); err != nil {
			slog.Error("Failed to encode XML response", "error", err)
		}
	} else {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(data); err != nil {
			slog.Error("Failed to encode JSON response", "error", err)
		}
	}
}

// OrcidError is the body ORCID sends with an error status (error-3.0.xsd).
type OrcidError struct {
	XMLName          xml.Name `json:"-" xml:"http://www.orcid.org/ns/error error"`
	ResponseCode     int      `json:"response-code" xml:"http://www.orcid.org/ns/error response-code"`
	DeveloperMessage string   `json:"developer-message" xml:"http://www.orcid.org/ns/error developer-message"`
	UserMessage      string   `json:"user-message,omitempty" xml:"http://www.orcid.org/ns/error user-message,omitempty"`
	ErrorCode        int      `json:"error-code,omitempty" xml:"http://www.orcid.org/ns/error error-code,omitempty"`
}

// writeError sends an ORCID-style error body in the negotiated format.
func writeError(w http.ResponseWriter, r *http.Request, status int, message string) {
	writeErrorCode(w, r, status, 0, message)
}

// writeErrorCode is writeError with one of ORCID's numbered error codes (as
// listed in api_en.properties in ORCID-Source), or 0 for none.
func writeErrorCode(w http.ResponseWriter, r *http.Request, status, code int, message string) {
	writeResponseStatus(w, r, status, OrcidError{
		ResponseCode:     status,
		DeveloperMessage: fmt.Sprintf("%d %s: %s", status, http.StatusText(status), message),
		UserMessage:      message,
		ErrorCode:        code,
	})
}

// wantsJSON reports whether an Accept header prefers JSON to XML. ORCID serves
// JSON for application/json, application/orcid+json and
// application/vnd.orcid+json, and XML for the matching XML types or when no
// type is asked for. The higher q-value wins, and on a tie the type listed
// first wins.
func wantsJSON(accept string) bool {
	jsonQ, xmlQ := 0.0, 0.0
	jsonPos, xmlPos := -1, -1

	for pos, mediaRange := range strings.Split(accept, ",") {
		mediaType, params, _ := strings.Cut(mediaRange, ";")
		mediaType = strings.ToLower(strings.TrimSpace(mediaType))

		q := 1.0
		for _, param := range strings.Split(params, ";") {
			key, value, _ := strings.Cut(param, "=")
			if strings.TrimSpace(key) == "q" {
				if v, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					q = v
				}
			}
		}

		switch {
		case strings.HasSuffix(mediaType, "/json") || strings.HasSuffix(mediaType, "+json"):
			if q > jsonQ {
				jsonQ, jsonPos = q, pos
			}
		case strings.HasSuffix(mediaType, "/xml") || strings.HasSuffix(mediaType, "+xml"):
			if q > xmlQ {
				xmlQ, xmlPos = q, pos
			}
		}
	}

	if jsonQ == 0 {
		return false
	}
	return jsonQ > xmlQ || (jsonQ == xmlQ && jsonPos < xmlPos)
}

// --- Endpoint Implementations ---

// lookupRecord finds the seeded record for the request's {orcid}, or sends
// ORCID's 404 error and returns nil.
func lookupRecord(w http.ResponseWriter, r *http.Request) *models.Record {
	storeMutex.RLock()
	record, ok := personStore[r.PathValue("orcid")]
	storeMutex.RUnlock()

	if !ok {
		writeErrorCode(w, r, http.StatusNotFound, 9016, "The resource was not found.")
		return nil
	}
	return record
}

// handleGetRecord answers with the person's record and their current works.
func handleGetRecord(w http.ResponseWriter, r *http.Request) {
	record := lookupRecord(w, r)
	if record == nil {
		return
	}
	activities := *record.ActivitiesSummary
	activities.Works = worksSummary(r.PathValue("orcid"))
	activities.LastModifiedDate = laterDate(activities.LastModifiedDate, activities.Works.LastModifiedDate)
	withWorks := *record
	withWorks.ActivitiesSummary = &activities
	writeResponse(w, r, &withWorks)
}

func handleGetPerson(w http.ResponseWriter, r *http.Request) {
	if record := lookupRecord(w, r); record != nil {
		writeResponse(w, r, record.Person)
	}
}

func handleGetEmployments(w http.ResponseWriter, r *http.Request) {
	if record := lookupRecord(w, r); record != nil {
		writeResponse(w, r, record.ActivitiesSummary.Employments)
	}
}

// --- Single employments (canned; works are in works.go) ---

// GenericEmploymentResponse is a simplified employment, covering a few fields.
type GenericEmploymentResponse struct {
	XMLName        xml.Name             `json:"-" xml:"http://www.orcid.org/ns/employment employment"`
	PutCode        int                  `json:"put-code" xml:"put-code,attr"`
	DepartmentName string               `json:"department-name" xml:"http://www.orcid.org/ns/common department-name"`
	RoleTitle      string               `json:"role-title" xml:"http://www.orcid.org/ns/common role-title"`
	StartDate      *models.FuzzyDate    `json:"start-date" xml:"http://www.orcid.org/ns/common start-date"`
	Organization   *models.Organization `json:"organization" xml:"http://www.orcid.org/ns/common organization"`
}

// mockEmployment is the canned employment returned for any put-code.
func mockEmployment(putCode int) GenericEmploymentResponse {
	return GenericEmploymentResponse{
		PutCode:        putCode,
		DepartmentName: "Mock Department",
		RoleTitle:      "Mock Researcher",
		Organization: &models.Organization{
			Name:    "Mock Org",
			Address: &models.OrganizationAddress{City: "Mock City", Country: "US"},
		},
		StartDate: &models.FuzzyDate{Year: &models.Value{Value: "2020"}},
	}
}

func handleGetEmployment(w http.ResponseWriter, r *http.Request) {
	putCode, _ := strconv.Atoi(r.PathValue("putCode"))
	writeResponse(w, r, mockEmployment(putCode))
}

func handlePostEmployment(w http.ResponseWriter, r *http.Request) {
	writeCreated(w, r, "employment", rand.Int63n(900_000_000)+100_000_000)
}

// handlePutEmployment answers like ORCID, with the updated item. Nothing is
// stored, so that is the canned employment.
func handlePutEmployment(w http.ResponseWriter, r *http.Request) {
	handleGetEmployment(w, r)
}

// writeCreated answers a POST of a new activity like ORCID does: 201 Created,
// no body, and the new item's URL in the Location header. Clients such as
// DSpace read the put-code from the end of that URL.
func writeCreated(w http.ResponseWriter, r *http.Request, activity string, putCode int64) {
	path := fmt.Sprintf("/v3.0/%s/%s/%d", r.PathValue("orcid"), activity, putCode)
	w.Header().Set("Location", serverURL(r)+path)
	w.WriteHeader(http.StatusCreated)
}

// handleDeleteActivity answers a DELETE like ORCID does: 204 No Content.
// Employments use it; nothing is stored, so there is nothing to remove.
func handleDeleteActivity(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// serverURL is the scheme and host the client used to reach this server, so
// Location headers point back at the mock rather than at orcid.org.
func serverURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")

	// Simple mock: if query contains "error", return error, else return fake results
	if strings.Contains(query, "error") {
		writeError(w, r, http.StatusInternalServerError, "Search failed (the query contained \"error\").")
		return
	}

	resp := models.Search{
		NumFound: 1,
		Results: []*models.SearchResult{
			{
				OrcidIdentifier: &models.OrcidId{
					Uri:  "https://orcid.org/0000-0001-2345-6789",
					Path: "0000-0001-2345-6789",
					Host: "orcid.org",
				},
			},
		},
	}

	writeResponse(w, r, resp)
}

// personSource credits an item to the person themselves, as if they had added
// it on orcid.org.
func personSource(orcid string) *models.Source {
	return &models.Source{
		SourceOrcid: &models.OrcidId{
			Uri:  fmt.Sprintf("https://orcid.org/%s", orcid),
			Path: orcid,
			Host: "orcid.org",
		},
		SourceName: &models.SourceName{Value: "MOAT Service"},
	}
}

// createMockRecord builds a seeded person's record. Its works are left out:
// handleGetRecord adds them from workStore.
func createMockRecord(orcid, givenName, familyName, bio string) *models.Record {
	now := models.NewDate(time.Now())
	yes := true
	source := personSource(orcid)

	person := models.Person{
		Path: "/" + orcid + "/person",
		Name: &models.PersonName{
			Visibility:       "public",
			CreatedDate:      now,
			LastModifiedDate: now,
			GivenNames:       &models.Value{Value: givenName},
			FamilyName:       &models.Value{Value: familyName},
			CreditName:       &models.Value{Value: fmt.Sprintf("%s. %s", string(givenName[0]), familyName)},
		},
		Biography: &models.Biography{
			Visibility:       "public",
			CreatedDate:      now,
			LastModifiedDate: now,
			Content:          bio,
		},
		Emails: &models.Emails{
			Emails: []*models.Email{
				{
					Visibility:       "public",
					Verified:         &yes,
					Primary:          &yes,
					CreatedDate:      now,
					LastModifiedDate: now,
					Email:            fmt.Sprintf("%s.%s@mock.edu", strings.ToLower(givenName), strings.ToLower(familyName)),
					Source:           source,
				},
			},
		},
		ResearcherUrls: &models.ResearcherUrls{
			LastModifiedDate: now,
			ResearcherUrls: []*models.ResearcherUrl{
				{
					Visibility:       "public",
					CreatedDate:      now,
					LastModifiedDate: now,
					UrlName:          "Personal Website",
					Url:              &models.Value{Value: fmt.Sprintf("https://%s.%s.mock", strings.ToLower(givenName), strings.ToLower(familyName))},
					Source:           source,
				},
			},
		},
	}

	putCode := func(n int64) *int64 { return &n }

	return &models.Record{
		Path: "/" + orcid,
		OrcidIdentifier: &models.OrcidId{
			Uri:  fmt.Sprintf("https://orcid.org/%s", orcid),
			Path: orcid,
			Host: "orcid.org",
		},
		Preferences: &models.Preferences{Locale: "en"},
		History: &models.History{
			CreationMethod:       "API",
			SubmissionDate:       now,
			LastModifiedDate:     now,
			Claimed:              &yes,
			VerifiedEmail:        &yes,
			VerifiedPrimaryEmail: &yes,
		},
		Person: &person,
		ActivitiesSummary: &models.ActivitiesSummary{
			Path:             "/" + orcid + "/activities",
			LastModifiedDate: now,
			Employments: &models.Employments{
				Path:             "/" + orcid + "/employments",
				LastModifiedDate: now,
				Groups: []*models.EmploymentGroup{
					{
						LastModifiedDate: now,
						ExternalIds:      &models.ExternalIds{},
						Summaries: []*models.EmploymentSummary{
							{
								PutCode:          putCode(789012),
								Path:             "/" + orcid + "/employment/789012",
								Visibility:       "public",
								DisplayIndex:     "0",
								CreatedDate:      now,
								LastModifiedDate: now,
								Source:           source,
								DepartmentName:   "Mock Department",
								RoleTitle:        "Mock Researcher",
								StartDate:        &models.FuzzyDate{Year: &models.Value{Value: "2020"}},
								Organization: &models.Organization{
									Name:    "Mock University",
									Address: &models.OrganizationAddress{City: "Mock City", Country: "US"},
								},
							},
						},
					},
				},
			},
		},
	}
}
