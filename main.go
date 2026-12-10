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
	"net/url"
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

// --- Data Models (Simplified ORCID v3 JSON) ---

// TokenResponse represents the OAuth 2.0 response
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	Name         string `json:"name"`
	ORCID        string `json:"orcid"`
}

// OrcidRecord represents the root of the record response
type OrcidRecord struct {
	XMLName         xml.Name        `json:"-" xml:"record"`
	OrcidIdentifier OrcidIdentifier `json:"orcid-identifier" xml:"http://www.orcid.org/ns/common orcid-identifier"`
	Person          models.Person   `json:"person" xml:"person"`
	Activities      Activities      `json:"activities-summary" xml:"activities-summary"`
}

type OrcidIdentifier struct {
	Uri  string `json:"uri" xml:"http://www.orcid.org/ns/common uri"`
	Path string `json:"path" xml:"http://www.orcid.org/ns/common path"`
	Host string `json:"host" xml:"http://www.orcid.org/ns/common host"`
}

// Value is a string that ORCID's JSON wraps in {"value": ...} but its XML
// writes as plain element text.
type Value struct {
	Value string `json:"value" xml:",chardata"`
}

type Activities struct {
	Works      WorkSummaryGroup       `json:"works" xml:"works"`
	Employment EmploymentSummaryGroup `json:"employments" xml:"employments"`
}

type WorkSummaryGroup struct {
	Group []WorkGroup `json:"group" xml:"group"`
}

type WorkGroup struct {
	WorkSummary []WorkSummary `json:"work-summary" xml:"work-summary"`
}

type WorkSummary struct {
	PutCode      int          `json:"put-code" xml:"put-code"`
	Title        Title        `json:"title" xml:"title"`
	Type         string       `json:"type" xml:"type"`
	LastModified LastModified `json:"last-modified-date" xml:"last-modified-date"`
}

type EmploymentSummaryGroup struct {
	AffiliationGroup []AffiliationGroup `json:"affiliation-group" xml:"affiliation-group"`
}

type AffiliationGroup struct {
	Summaries []EmploymentSummary `json:"employment-summary" xml:"employment-summary"`
}

type EmploymentSummary struct {
	PutCode        int    `json:"put-code" xml:"put-code"`
	DepartmentName string `json:"department-name" xml:"department-name"`
	RoleTitle      string `json:"role-title" xml:"role-title"`
	Organization   Org    `json:"organization" xml:"organization"`
}

type Org struct {
	Name    string      `json:"name" xml:"http://www.orcid.org/ns/common name"`
	Address *OrgAddress `json:"address,omitempty" xml:"http://www.orcid.org/ns/common address,omitempty"`
}

type OrgAddress struct {
	City    string `json:"city" xml:"http://www.orcid.org/ns/common city"`
	Region  string `json:"region,omitempty" xml:"http://www.orcid.org/ns/common region,omitempty"`
	Country string `json:"country" xml:"http://www.orcid.org/ns/common country"`
}

type Title struct {
	Title Value `json:"title" xml:"http://www.orcid.org/ns/common title"`
}

type LastModified struct {
	Value int64 `json:"value" xml:"value"` // Unix timestamp
}

// SearchResponse represents a search result
type SearchResponse struct {
	XMLName  xml.Name       `json:"-" xml:"http://www.orcid.org/ns/search search"`
	Result   []SearchResult `json:"result" xml:"http://www.orcid.org/ns/search result"`
	NumFound int            `json:"num-found" xml:"num-found,attr"`
}

type SearchResult struct {
	OrcidIdentifier OrcidIdentifier `json:"orcid-identifier" xml:"http://www.orcid.org/ns/common orcid-identifier"`
}

// --- In-Memory Store ---

var (
	// Store works and employments by ORCID -> PutCode -> Data
	// For simplicity, we store raw JSON bytes to mock persistence
	dataStore   = make(map[string]map[string]map[int][]byte)
	personStore = make(map[string]OrcidRecord)
	storeMutex  sync.RWMutex

	// Version is injected at build time
	Version = "dev"
)

func init() {
	// Initialize store with demo users
	people := []struct {
		orcid, given, family, bio string
	}{
		{"0000-0001-2345-6789", "Sofia", "Garcia", "Sofia Garcia is a researcher in the field of Computer Science."},
		{"0000-0002-1001-2002", "John", "Smith", "John Smith studies Physics."},
		{"0000-0003-3003-4004", "Wei", "Chen", "Wei Chen is a Biologist."},
		{"0000-0004-5005-6006", "Priya", "Patel", "Priya Patel works in Chemistry."},
		{"0000-0005-7007-8008", "Ahmed", "Al-Fayed", "Ahmed Al-Fayed is a Mathematician."},
		{"0000-0006-9009-0000", "Elena", "Popov", "Elena Popov researches History."},
	}

	for _, p := range people {
		rec := createMockRecord(p.orcid, p.given, p.family, p.bio)
		personStore[p.orcid] = rec

		dataStore[p.orcid] = map[string]map[int][]byte{
			"work":       make(map[int][]byte),
			"employment": make(map[int][]byte),
		}
	}
}

// --- Handlers ---

func main() {
	// Configure structured logger with Debug level
	opts := &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, opts))
	slog.SetDefault(logger)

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

	// 2. Record Retrieval (Public & Member)
	mux.HandleFunc("GET /v3.0/{orcid}/record", handleGetRecord)
	mux.HandleFunc("GET /v3.0/{orcid}/person", handleGetPerson)

	// 3. Works (GET, POST, PUT, DELETE)
	mux.HandleFunc("GET /v3.0/{orcid}/work/{putCode}", handleGetWork)
	mux.HandleFunc("POST /v3.0/{orcid}/work", handlePostWork)
	mux.HandleFunc("PUT /v3.0/{orcid}/work/{putCode}", handlePutWork)
	mux.HandleFunc("DELETE /v3.0/{orcid}/work/{putCode}", handleDeleteActivity)

	// 4. Employment (GET, POST, PUT, DELETE)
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
}

// writeError sends an ORCID-style error body in the negotiated format.
func writeError(w http.ResponseWriter, r *http.Request, status int, message string) {
	writeResponseStatus(w, r, status, OrcidError{
		ResponseCode:     status,
		DeveloperMessage: fmt.Sprintf("%d %s: %s", status, http.StatusText(status), message),
		UserMessage:      message,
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

func handleToken(w http.ResponseWriter, r *http.Request) {
	// Parse form data
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Mock response
	resp := TokenResponse{
		AccessToken:  "mock-access-token-12345",
		TokenType:    "bearer",
		RefreshToken: "mock-refresh-token-67890",
		ExpiresIn:    631138518, // ~20 years
		Scope:        "/read-limited /activities/update",
		Name:         "Sofia Garcia",
		ORCID:        "0000-0001-2345-6789",
	}

	// Token endpoint always returns JSON
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(resp)
}

func handleAuthorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	redirectURI := query.Get("redirect_uri")
	state := query.Get("state")

	if redirectURI == "" {
		http.Error(w, "Missing redirect_uri", http.StatusBadRequest)
		return
	}
	target, err := url.Parse(redirectURI)
	if err != nil || !target.IsAbs() {
		http.Error(w, "Invalid redirect_uri", http.StatusBadRequest)
		return
	}

	// In a real app, we would show a login screen here.
	// Since this is a mock, we immediately redirect with a code.

	// The redirect URI may already have a query string, which must be kept
	// (RFC 6749 section 3.1.2), so the new parameters are appended to it.
	params := url.Values{"code": {"mock-auth-code-12345"}}
	if state != "" {
		params.Set("state", state)
	}
	if target.RawQuery != "" {
		target.RawQuery += "&"
	}
	target.RawQuery += params.Encode()

	http.Redirect(w, r, target.String(), http.StatusFound)
}

func handleGetRecord(w http.ResponseWriter, r *http.Request) {
	orcid := r.PathValue("orcid")

	storeMutex.RLock()
	record, ok := personStore[orcid]
	storeMutex.RUnlock()

	if !ok {
		writeError(w, r, http.StatusNotFound, "The resource was not found.")
		return
	}

	writeResponse(w, r, record)
}

func handleGetPerson(w http.ResponseWriter, r *http.Request) {
	orcid := r.PathValue("orcid")

	storeMutex.RLock()
	record, ok := personStore[orcid]
	storeMutex.RUnlock()

	if !ok {
		writeError(w, r, http.StatusNotFound, "The resource was not found.")
		return
	}

	writeResponse(w, r, record.Person)
}

// --- Generic Activity Handlers ---

// Helper struct for generic responses (needs XML tags too)
type GenericWorkResponse struct {
	XMLName         xml.Name `json:"-" xml:"http://www.orcid.org/ns/work work"`
	PutCode         int      `json:"put-code" xml:"put-code,attr"`
	Title           Title    `json:"title" xml:"http://www.orcid.org/ns/work title"`
	Type            string   `json:"type" xml:"http://www.orcid.org/ns/work type"`
	PublicationDate DateYear `json:"publication-date" xml:"http://www.orcid.org/ns/common publication-date"`
}

type DateYear struct {
	Year Value `json:"year" xml:"http://www.orcid.org/ns/common year"`
}

// mockWork is the canned work returned for any put-code.
func mockWork(putCode int) GenericWorkResponse {
	return GenericWorkResponse{
		Type:    "journal-article",
		PutCode: putCode,
		Title: Title{
			Title: Value{Value: "Retrieved Mock Work"},
		},
		PublicationDate: DateYear{
			Year: Value{Value: "2023"},
		},
	}
}

func handleGetWork(w http.ResponseWriter, r *http.Request) {
	putCode, _ := strconv.Atoi(r.PathValue("putCode"))
	writeResponse(w, r, mockWork(putCode))
}

func handlePostWork(w http.ResponseWriter, r *http.Request) {
	writeCreated(w, r, "work")
}

// handlePutWork answers like ORCID, with the updated item. Nothing is stored,
// so that is the canned work.
func handlePutWork(w http.ResponseWriter, r *http.Request) {
	handleGetWork(w, r)
}

// Helper structs for employment
type GenericEmploymentResponse struct {
	XMLName        xml.Name `json:"-" xml:"http://www.orcid.org/ns/employment employment"`
	PutCode        int      `json:"put-code" xml:"put-code,attr"`
	DepartmentName string   `json:"department-name" xml:"http://www.orcid.org/ns/common department-name"`
	RoleTitle      string   `json:"role-title" xml:"http://www.orcid.org/ns/common role-title"`
	StartDate      DateYear `json:"start-date" xml:"http://www.orcid.org/ns/common start-date"`
	Organization   Org      `json:"organization" xml:"http://www.orcid.org/ns/common organization"`
}

// mockEmployment is the canned employment returned for any put-code.
func mockEmployment(putCode int) GenericEmploymentResponse {
	return GenericEmploymentResponse{
		PutCode:        putCode,
		DepartmentName: "Mock Department",
		RoleTitle:      "Mock Researcher",
		Organization:   Org{Name: "Mock Org", Address: &OrgAddress{City: "Mock City", Country: "US"}},
		StartDate: DateYear{
			Year: Value{Value: "2020"},
		},
	}
}

func handleGetEmployment(w http.ResponseWriter, r *http.Request) {
	putCode, _ := strconv.Atoi(r.PathValue("putCode"))
	writeResponse(w, r, mockEmployment(putCode))
}

func handlePostEmployment(w http.ResponseWriter, r *http.Request) {
	writeCreated(w, r, "employment")
}

// handlePutEmployment answers like ORCID, with the updated item. Nothing is
// stored, so that is the canned employment.
func handlePutEmployment(w http.ResponseWriter, r *http.Request) {
	handleGetEmployment(w, r)
}

// writeCreated answers a POST of a new activity like ORCID does: 201 Created,
// no body, and the new item's URL in the Location header. Clients such as
// DSpace read the put-code from the end of that URL.
func writeCreated(w http.ResponseWriter, r *http.Request, activity string) {
	putCode := rand.Intn(999999) + 100000
	path := fmt.Sprintf("/v3.0/%s/%s/%d", r.PathValue("orcid"), activity, putCode)
	w.Header().Set("Location", serverURL(r)+path)
	w.WriteHeader(http.StatusCreated)
}

// handleDeleteActivity answers a DELETE like ORCID does: 204 No Content.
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

	resp := SearchResponse{
		NumFound: 1,
		Result: []SearchResult{
			{
				OrcidIdentifier: OrcidIdentifier{
					Uri:  "https://orcid.org/0000-0001-2345-6789",
					Path: "0000-0001-2345-6789",
					Host: "orcid.org",
				},
			},
		},
	}

	writeResponse(w, r, resp)
}

func createMockRecord(orcid, givenName, familyName, bio string) OrcidRecord {
	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	strPtr := func(s string) *string { return &s }
	yes := true

	person := models.Person{
		Path: "/" + orcid + "/person",
		Name: &models.PersonName{
			Visibility:       "public",
			CreatedDate:      strPtr(now),
			LastModifiedDate: strPtr(now),
			GivenNames:       givenName,
			FamilyName:       familyName,
			CreditName:       fmt.Sprintf("%s. %s", string(givenName[0]), familyName),
		},
		Biography: &models.Biography{
			Visibility:       "public",
			CreatedDate:      strPtr(now),
			LastModifiedDate: strPtr(now),
			Content:          bio,
		},
		Emails: &models.Emails{
			Emails: []*models.Email{
				{
					Visibility:       "public",
					Verified:         &yes,
					Primary:          &yes,
					CreatedDate:      strPtr(now),
					LastModifiedDate: strPtr(now),
					Email:            fmt.Sprintf("%s.%s@mock.edu", strings.ToLower(givenName), strings.ToLower(familyName)),
					Source: &models.Source{
						SourceOrcid: &models.SourceOrcid{
							Uri:  fmt.Sprintf("https://orcid.org/%s", orcid),
							Path: orcid,
							Host: "orcid.org",
						},
						SourceName: &models.SourceName{
							Value: "MOAT Service",
						},
					},
				},
			},
		},
		ResearcherUrls: &models.ResearcherUrls{
			LastModifiedDate: strPtr(now),
			ResearcherUrls: []*models.ResearcherUrl{
				{
					Visibility:       "public",
					CreatedDate:      strPtr(now),
					LastModifiedDate: strPtr(now),
					UrlName:          "Personal Website",
					Url:              fmt.Sprintf("https://%s.%s.mock", strings.ToLower(givenName), strings.ToLower(familyName)),
					Source: &models.Source{
						SourceOrcid: &models.SourceOrcid{
							Uri:  fmt.Sprintf("https://orcid.org/%s", orcid),
							Path: orcid,
							Host: "orcid.org",
						},
						SourceName: &models.SourceName{
							Value: "MOAT Service",
						},
					},
				},
			},
		},
	}

	return OrcidRecord{
		OrcidIdentifier: OrcidIdentifier{
			Uri:  fmt.Sprintf("https://orcid.org/%s", orcid),
			Path: orcid,
			Host: "orcid.org",
		},
		Person: person,
		Activities: Activities{
			Works: WorkSummaryGroup{
				Group: []WorkGroup{
					{
						WorkSummary: []WorkSummary{
							{
								PutCode:      123456,
								Title:        Title{Title: Value{Value: "Mock Paper Title"}},
								Type:         "journal-article",
								LastModified: LastModified{Value: time.Now().UnixMilli()},
							},
						},
					},
				},
			},
			Employment: EmploymentSummaryGroup{
				AffiliationGroup: []AffiliationGroup{
					{
						Summaries: []EmploymentSummary{
							{
								PutCode:        789012,
								DepartmentName: "Mock Department",
								RoleTitle:      "Mock Researcher",
								Organization:   Org{Name: "Mock University", Address: &OrgAddress{City: "Mock City", Country: "US"}},
							},
						},
					},
				},
			},
		},
	}
}
