package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"moat/models"
)

func TestHandleAuthorize(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest("GET", "/oauth/authorize?redirect_uri=http://example.com", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("Expected status Found, got %v", w.Code)
	}

	loc := w.Header().Get("Location")
	if !strings.Contains(loc, "http://example.com") {
		t.Errorf("Expected redirect to example.com, got %s", loc)
	}
	if !strings.Contains(loc, "code=") {
		t.Errorf("Expected code in redirect params, got %s", loc)
	}
}

func TestHandleAuthorizeRedirectParams(t *testing.T) {
	tests := []struct {
		name, redirectURI, state string
		want                     url.Values
	}{
		{
			name:        "DSpace-style redirect, no state",
			redirectURI: "https://dspace.example.edu/server/api/authn/orcid",
			want:        url.Values{"code": {"mock-auth-code-12345"}},
		},
		{
			name:        "existing query string is kept",
			redirectURI: "https://app.example/cb?redirectUrl=https://app.example/home",
			state:       "xyz",
			want: url.Values{
				"redirectUrl": {"https://app.example/home"},
				"code":        {"mock-auth-code-12345"},
				"state":       {"xyz"},
			},
		},
		{
			name:        "state with reserved characters round-trips",
			redirectURI: "https://app.example/cb",
			state:       "a b&c=d",
			want:        url.Values{"code": {"mock-auth-code-12345"}, "state": {"a b&c=d"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := url.Values{"redirect_uri": {tt.redirectURI}}
			if tt.state != "" {
				q.Set("state", tt.state)
			}
			req := httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil)
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, req)

			if w.Code != http.StatusFound {
				t.Fatalf("Expected status Found, got %v", w.Code)
			}
			loc, err := url.Parse(w.Header().Get("Location"))
			if err != nil {
				t.Fatalf("Unparseable Location %q: %v", w.Header().Get("Location"), err)
			}
			base, _ := url.Parse(tt.redirectURI)
			if loc.Scheme != base.Scheme || loc.Host != base.Host || loc.Path != base.Path {
				t.Errorf("Expected redirect to %s, got %s", tt.redirectURI, loc)
			}
			if got := loc.Query(); got.Encode() != tt.want.Encode() {
				t.Errorf("Expected query %v, got %v", tt.want, got)
			}
		})
	}
}

func TestHandleAuthorizeInvalidRedirect(t *testing.T) {
	req := httptest.NewRequest("GET", "/oauth/authorize?redirect_uri=not-a-url", nil)
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status Bad Request, got %v", w.Code)
	}
}

func TestHandleAuthorizeMissingRedirect(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest("GET", "/oauth/authorize", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status Bad Request, got %v", w.Code)
	}
}

func TestHandleToken(t *testing.T) {
	handler := setupRouter()

	data := url.Values{}
	data.Set("client_id", "APP-123")
	data.Set("grant_type", "client_credentials")

	req := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(data.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %v", w.Code)
	}

	var resp TokenResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Errorf("Failed to decode response: %v", err)
	}

	if resp.AccessToken == "" {
		t.Error("Expected access token in response")
	}
}

func TestHandleGetRecord(t *testing.T) {
	handler := setupRouter()
	orcid := "0000-0001-2345-6789" // Sofia Garcia

	req := httptest.NewRequest("GET", "/v3.0/"+orcid+"/record", nil)
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %v", w.Code)
	}

	var rec models.Record
	if err := json.NewDecoder(w.Body).Decode(&rec); err != nil {
		t.Errorf("Failed to decode response: %v", err)
	}

	if rec.OrcidIdentifier == nil || rec.OrcidIdentifier.Path != orcid {
		t.Errorf("Expected ORCID %s, got %+v", orcid, rec.OrcidIdentifier)
	}
}

func TestHandleGetPerson(t *testing.T) {
	handler := setupRouter()
	orcid := "0000-0001-2345-6789"

	req := httptest.NewRequest("GET", "/v3.0/"+orcid+"/person", nil)
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %v", w.Code)
	}

	var person models.Person
	if err := json.NewDecoder(w.Body).Decode(&person); err != nil {
		t.Errorf("Failed to decode response: %v", err)
	}

	if person.Name == nil || person.Name.GivenNames == nil || person.Name.GivenNames.Value != "Sofia" {
		t.Errorf("Expected given name Sofia, got %+v", person.Name)
	}
}

// TestGetPersonXMLForDSpace fetches /person the way DSpace's ORCID login does
// (no Accept header, so XML) and checks the fields it reads. DSpace only uses
// emails marked verified="true", preferring primary="true", so a mock email
// without those attributes leaves new users unable to log in.
func TestGetPersonXMLForDSpace(t *testing.T) {
	orcid := "0000-0001-2345-6789"
	req := httptest.NewRequest("GET", "/v3.0/"+orcid+"/person", nil)
	req.Header.Set("Authorization", "Bearer mock-access-token-12345")
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status OK, got %v", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "xml") {
		t.Fatalf("Expected XML by default, got Content-Type %q", ct)
	}

	var person models.Person
	if err := xml.Unmarshal(w.Body.Bytes(), &person); err != nil {
		t.Fatalf("Failed to unmarshal person XML: %v", err)
	}
	if person.Name == nil || person.Name.GivenNames == nil || person.Name.GivenNames.Value != "Sofia" ||
		person.Name.FamilyName == nil || person.Name.FamilyName.Value != "Garcia" {
		t.Errorf("Expected name Sofia Garcia, got %+v", person.Name)
	}
	if person.Name != nil && person.Name.Visibility != "public" {
		t.Errorf("Expected lowercase visibility \"public\", got %q", person.Name.Visibility)
	}

	// Same selection as DSpace's OrcidAuthenticationBean.getEmail.
	var chosen string
	if person.Emails != nil {
		for _, e := range person.Emails.Emails {
			if e.Verified == nil || !*e.Verified || e.Email == "" {
				continue
			}
			if chosen == "" || (e.Primary != nil && *e.Primary) {
				chosen = e.Email
			}
		}
	}
	if chosen != "sofia.garcia@mock.edu" {
		t.Errorf("Expected a verified email sofia.garcia@mock.edu, got %q", chosen)
	}
}

func TestHandleGetWork(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest("GET", "/v3.0/0000-0001-2345-6789/work/123", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %v", w.Code)
	}
}

func TestHandleGetEmployment(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest("GET", "/v3.0/0000-0001-2345-6789/employment/123", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %v", w.Code)
	}
}

func TestHandleSearch(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest("GET", "/v3.0/search?q=test", nil)
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %v", w.Code)
	}

	var resp models.Search
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Errorf("Failed to decode response: %v", err)
	}

	if resp.NumFound != 1 {
		t.Errorf("Expected 1 result, got %d", resp.NumFound)
	}
}

func TestHandleSearchError(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest("GET", "/v3.0/search?q=error", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Expected status 500, got %v", w.Code)
	}
}

func TestWantsJSON(t *testing.T) {
	tests := []struct {
		accept string
		want   bool
	}{
		{"", false},
		{"*/*", false},
		{"application/xml", false},
		{"application/vnd.orcid+xml", false},
		{"application/orcid+xml", false},
		{"application/json", true},
		{"application/vnd.orcid+json", true},
		{"application/orcid+json", true},
		{"application/json, text/plain, */*", true},
		{"Application/JSON", true},
		{"application/xml, application/json;q=0.5", false},
		{"application/xml;q=0.5, application/json", true},
		{"application/json, application/xml", true},
		{"application/xml, application/json", false},
		{"application/json;q=0", false},
	}
	for _, tt := range tests {
		if got := wantsJSON(tt.accept); got != tt.want {
			t.Errorf("wantsJSON(%q) = %v, want %v", tt.accept, got, tt.want)
		}
	}
}

func TestGetPersonVendorJSON(t *testing.T) {
	req := httptest.NewRequest("GET", "/v3.0/0000-0001-2345-6789/person", nil)
	req.Header.Set("Accept", "application/vnd.orcid+json")
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "json") {
		t.Errorf("Expected JSON for application/vnd.orcid+json, got Content-Type %q", ct)
	}
}

// assertORCIDXML checks that body is XML rooted at {space}local whose elements
// are all in ORCID namespaces. Go's decoder reports an undeclared prefix such
// as "work:" as the namespace "work", so this also catches unbound prefixes,
// which strict parsers (like JAXB's) reject outright.
func assertORCIDXML(t *testing.T, body []byte, space, local string) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(body))
	sawRoot := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Invalid XML: %v\n%s", err, body)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !sawRoot {
			sawRoot = true
			if se.Name.Space != space || se.Name.Local != local {
				t.Errorf("Expected root {%s}%s, got {%s}%s", space, local, se.Name.Space, se.Name.Local)
			}
		}
		if !strings.HasPrefix(se.Name.Space, "http://www.orcid.org/ns/") {
			t.Errorf("Element %q has namespace %q, want an ORCID namespace", se.Name.Local, se.Name.Space)
		}
	}
	if !sawRoot {
		t.Fatalf("No root element in XML: %s", body)
	}
}

func TestActivityAndSearchXMLNamespaces(t *testing.T) {
	tests := []struct {
		path, space, local string
	}{
		{"/v3.0/0000-0001-2345-6789/record", "http://www.orcid.org/ns/record", "record"},
		{"/v3.0/0000-0001-2345-6789/person", "http://www.orcid.org/ns/person", "person"},
		{"/v3.0/0000-0001-2345-6789/works", "http://www.orcid.org/ns/activities", "works"},
		{"/v3.0/0000-0001-2345-6789/employments", "http://www.orcid.org/ns/activities", "employments"},
		{"/v3.0/0000-0001-2345-6789/work/123", "http://www.orcid.org/ns/work", "work"},
		{"/v3.0/0000-0001-2345-6789/employment/123", "http://www.orcid.org/ns/employment", "employment"},
		{"/v3.0/search?q=test", "http://www.orcid.org/ns/search", "search"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("Expected status OK, got %v", w.Code)
			}
			assertORCIDXML(t, w.Body.Bytes(), tt.space, tt.local)
		})
	}
}

func TestGetWorkXMLFields(t *testing.T) {
	req := httptest.NewRequest("GET", "/v3.0/0000-0001-2345-6789/work/123", nil)
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	// Decode with a struct written from ORCID's work sample, independent of
	// the handler's own struct. (Namespaces are checked by assertORCIDXML;
	// encoding/xml cannot put them in a>b paths.)
	var work struct {
		PutCode int    `xml:"put-code,attr"`
		Title   string `xml:"title>title"`
		Type    string `xml:"http://www.orcid.org/ns/work type"`
		Year    string `xml:"publication-date>year"`
	}
	if err := xml.Unmarshal(w.Body.Bytes(), &work); err != nil {
		t.Fatalf("Failed to unmarshal work XML: %v", err)
	}
	if work.PutCode != 123 || work.Title == "" || work.Type != "journal-article" || work.Year == "" {
		t.Errorf("Unexpected work fields: %+v\n%s", work, w.Body.String())
	}
}

func TestSearchXMLNumFound(t *testing.T) {
	req := httptest.NewRequest("GET", "/v3.0/search?q=test", nil)
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	var search struct {
		NumFound int      `xml:"num-found,attr"`
		Paths    []string `xml:"result>orcid-identifier>path"`
	}
	if err := xml.Unmarshal(w.Body.Bytes(), &search); err != nil {
		t.Fatalf("Failed to unmarshal search XML: %v", err)
	}
	if search.NumFound != 1 || len(search.Paths) != 1 || search.Paths[0] != "0000-0001-2345-6789" {
		t.Errorf("Unexpected search result: %+v\n%s", search, w.Body.String())
	}
}

func TestActivityWrites(t *testing.T) {
	for _, activity := range []string{"work", "employment"} {
		base := "/v3.0/0000-0001-2345-6789/" + activity

		t.Run("POST "+activity, func(t *testing.T) {
			req := httptest.NewRequest("POST", "http://moat.test:8080"+base, strings.NewReader("<ignored/>"))
			req.Header.Set("Content-Type", "application/vnd.orcid+xml")
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, req)

			if w.Code != http.StatusCreated {
				t.Fatalf("Expected status Created, got %v", w.Code)
			}
			if w.Body.Len() != 0 {
				t.Errorf("Expected an empty body like ORCID's, got %q", w.Body.String())
			}
			// DSpace takes the put-code from after the Location's last "/".
			loc := w.Header().Get("Location")
			prefix := "http://moat.test:8080" + base + "/"
			putCode, err := strconv.Atoi(strings.TrimPrefix(loc, prefix))
			if !strings.HasPrefix(loc, prefix) || err != nil || putCode <= 0 {
				t.Errorf("Expected Location %s<put-code>, got %q", prefix, loc)
			}
		})

		t.Run("PUT "+activity, func(t *testing.T) {
			req := httptest.NewRequest("PUT", base+"/4242", strings.NewReader("<ignored/>"))
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("Expected status OK, got %v", w.Code)
			}
			assertORCIDXML(t, w.Body.Bytes(), "http://www.orcid.org/ns/"+activity, activity)
			var item struct {
				PutCode int `xml:"put-code,attr"`
			}
			if err := xml.Unmarshal(w.Body.Bytes(), &item); err != nil || item.PutCode != 4242 {
				t.Errorf("Expected the updated item with put-code 4242, got %q (err %v)", w.Body.String(), err)
			}
		})

		t.Run("DELETE "+activity, func(t *testing.T) {
			req := httptest.NewRequest("DELETE", base+"/4242", nil)
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, req)

			if w.Code != http.StatusNoContent {
				t.Errorf("Expected status No Content, got %v", w.Code)
			}
		})
	}
}

func TestErrorBodies(t *testing.T) {
	tests := []struct {
		path   string
		status int
	}{
		{"/v3.0/9999-9999-9999-9999/record", http.StatusNotFound},
		{"/v3.0/9999-9999-9999-9999/person", http.StatusNotFound},
		{"/v3.0/9999-9999-9999-9999/works", http.StatusNotFound},
		{"/v3.0/9999-9999-9999-9999/employments", http.StatusNotFound},
		{"/v3.0/search?q=error", http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.path+" XML", func(t *testing.T) {
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
			if w.Code != tt.status {
				t.Fatalf("Expected status %d, got %d", tt.status, w.Code)
			}
			assertORCIDXML(t, w.Body.Bytes(), "http://www.orcid.org/ns/error", "error")
		})

		t.Run(tt.path+" JSON", func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			req.Header.Set("Accept", "application/json")
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, req)
			if w.Code != tt.status {
				t.Fatalf("Expected status %d, got %d", tt.status, w.Code)
			}
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("Expected a JSON error body, got %q: %v", w.Body.String(), err)
			}
			if body["response-code"] != float64(tt.status) || body["developer-message"] == "" {
				t.Errorf("Unexpected error body: %v", body)
			}
		})
	}
}

// TestGetPersonJSONShape reads /person as untyped JSON, so it checks ORCID's
// key names and value wrapping rather than round-tripping through our structs.
func TestGetPersonJSONShape(t *testing.T) {
	person := getJSON(t, "/v3.0/0000-0001-2345-6789/person")

	checks := []struct {
		path []any
		want any
	}{
		{[]any{"name", "given-names", "value"}, "Sofia"},
		{[]any{"name", "family-name", "value"}, "Garcia"},
		{[]any{"name", "visibility"}, "public"},
		{[]any{"biography", "content"}, "Sofia Garcia is a researcher in the field of Computer Science."},
		{[]any{"emails", "email", 0, "email"}, "sofia.garcia@mock.edu"},
		{[]any{"emails", "email", 0, "verified"}, true},
		{[]any{"emails", "email", 0, "primary"}, true},
		{[]any{"emails", "email", 0, "source", "source-name", "value"}, "MOAT Service"},
		{[]any{"researcher-urls", "researcher-url", 0, "url-name"}, "Personal Website"},
		{[]any{"researcher-urls", "researcher-url", 0, "url", "value"}, "https://sofia.garcia.mock"},
	}
	for _, c := range checks {
		if got := jsonAt(person, c.path...); got != c.want {
			t.Errorf("%v = %#v, want %#v", c.path, got, c.want)
		}
	}
	if _, ok := jsonAt(person, "name", "created-date", "value").(float64); !ok {
		t.Errorf("Expected name.created-date to be {\"value\": <epoch millis>}, got %#v", jsonAt(person, "name", "created-date"))
	}
	if _, ok := person["XMLName"]; ok {
		t.Error("JSON should not include Go's XMLName field")
	}
}

// getJSON fetches path as JSON and decodes it without our structs.
func getJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: expected status OK, got %d", path, w.Code)
	}
	var v map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("GET %s: failed to decode JSON: %v\n%s", path, err, w.Body.String())
	}
	return v
}

// jsonAt follows a path of object keys (strings) and list indexes (ints).
func jsonAt(v any, path ...any) any {
	for _, p := range path {
		switch p := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[p]
		case int:
			l, _ := v.([]any)
			if p >= len(l) {
				return nil
			}
			v = l[p]
		}
	}
	return v
}

func TestGetRecordJSONShape(t *testing.T) {
	rec := getJSON(t, "/v3.0/0000-0001-2345-6789/record")

	work := []any{"activities-summary", "works", "group", 0, "work-summary", 0}
	employment := []any{"activities-summary", "employments", "affiliation-group", 0, "summaries", 0, "employment-summary"}
	checks := []struct {
		path []any
		want any
	}{
		{[]any{"path"}, "/0000-0001-2345-6789"},
		{[]any{"orcid-identifier", "path"}, "0000-0001-2345-6789"},
		{[]any{"preferences", "locale"}, "en"},
		{[]any{"history", "claimed"}, true},
		{[]any{"person", "name", "given-names", "value"}, "Sofia"},
		{append(work, "put-code"), float64(123456)},
		{append(work, "title", "title", "value"), "Mock Paper Title"},
		{append(work, "type"), "journal-article"},
		{append(work, "publication-date", "year", "value"), "2023"},
		{append(employment, "put-code"), float64(789012)},
		{append(employment, "role-title"), "Mock Researcher"},
		{append(employment, "organization", "name"), "Mock University"},
		{append(employment, "start-date", "year", "value"), "2020"},
	}
	for _, c := range checks {
		if got := jsonAt(rec, c.path...); got != c.want {
			t.Errorf("%v = %#v, want %#v", c.path, got, c.want)
		}
	}
}

func TestGetWorksAndEmployments(t *testing.T) {
	works := getJSON(t, "/v3.0/0000-0002-1001-2002/works")
	if got := jsonAt(works, "group", 0, "work-summary", 0, "title", "title", "value"); got != "Mock Paper Title" {
		t.Errorf("works: expected the seeded work summary, got %#v", got)
	}
	if got := jsonAt(works, "path"); got != "/0000-0002-1001-2002/works" {
		t.Errorf("works: expected path /0000-0002-1001-2002/works, got %#v", got)
	}

	employments := getJSON(t, "/v3.0/0000-0002-1001-2002/employments")
	if got := jsonAt(employments, "affiliation-group", 0, "summaries", 0, "employment-summary", "put-code"); got != float64(789012) {
		t.Errorf("employments: expected the seeded employment summary, got %#v", got)
	}
}
