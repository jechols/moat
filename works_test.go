package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"moat/models"
)

const sofia = "0000-0001-2345-6789"

// thesisXML is a thesis as DSpace pushes it: JAXB output of the ORCID model
// (application/vnd.orcid+xml), with dc.type "Thesis" mapped to
// dissertation-thesis, the item handle as a "self" identifier and its URL as
// the work's url, and dc.contributor.author as a first author.
const thesisXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<work:work xmlns:common="http://www.orcid.org/ns/common" xmlns:work="http://www.orcid.org/ns/work">
    <work:title>
        <common:title>Rivers of the Valley: A Hydrological History</common:title>
    </work:title>
    <work:short-description>A study of rivers.</work:short-description>
    <work:type>dissertation-thesis</work:type>
    <common:publication-date>
        <common:year>2024</common:year>
        <common:month>06</common:month>
        <common:day>14</common:day>
    </common:publication-date>
    <common:external-ids>
        <common:external-id>
            <common:external-id-type>handle</common:external-id-type>
            <common:external-id-value>1794/12345</common:external-id-value>
            <common:external-id-relationship>self</common:external-id-relationship>
        </common:external-id>
    </common:external-ids>
    <common:url>https://repository.example.edu/handle/1794/12345</common:url>
    <work:contributors>
        <work:contributor>
            <work:credit-name>Garcia, Sofia</work:credit-name>
            <work:contributor-attributes>
                <work:contributor-sequence>first</work:contributor-sequence>
                <work:contributor-role>author</work:contributor-role>
            </work:contributor-attributes>
        </work:contributor>
    </work:contributors>
    <common:language-code>en</common:language-code>
</work:work>`

// resetWorks gives a test the seeded works only, and puts them back after.
func resetWorks(t *testing.T) {
	t.Helper()
	seedWorkStore()
	t.Cleanup(seedWorkStore)
}

func sendWork(t *testing.T, method, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://moat.test:8080"+path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)
	return w
}

// postWork POSTs a work for Sofia and returns its put-code, read the way
// DSpace reads it: from after the last "/" of the Location header.
func postWork(t *testing.T, contentType, body string) int64 {
	t.Helper()
	w := sendWork(t, "POST", "/v3.0/"+sofia+"/work", contentType, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST work: expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if w.Body.Len() != 0 {
		t.Errorf("POST work: expected an empty body like ORCID's, got %q", w.Body.String())
	}
	loc := w.Header().Get("Location")
	prefix := "http://moat.test:8080/v3.0/" + sofia + "/work/"
	putCode, err := strconv.ParseInt(strings.TrimPrefix(loc, prefix), 10, 64)
	if !strings.HasPrefix(loc, prefix) || err != nil {
		t.Fatalf("POST work: expected Location %s<put-code>, got %q", prefix, loc)
	}
	return putCode
}

func getWork(t *testing.T, putCode int64) *models.Work {
	t.Helper()
	w := sendWork(t, "GET", fmt.Sprintf("/v3.0/%s/work/%d", sofia, putCode), "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET work %d: expected 200, got %d: %s", putCode, w.Code, w.Body.String())
	}
	assertORCIDXML(t, w.Body.Bytes(), "http://www.orcid.org/ns/work", "work")
	var work models.Work
	if err := xml.Unmarshal(w.Body.Bytes(), &work); err != nil {
		t.Fatalf("GET work %d: %v", putCode, err)
	}
	return &work
}

// assertWorkError checks for ORCID's XML error body with this status and
// error code, and a developer message containing want.
func assertWorkError(t *testing.T, w *httptest.ResponseRecorder, status, code int, want string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("expected status %d, got %d: %s", status, w.Code, w.Body.String())
	}
	assertORCIDXML(t, w.Body.Bytes(), "http://www.orcid.org/ns/error", "error")
	var e struct {
		Code      int    `xml:"http://www.orcid.org/ns/error error-code"`
		Developer string `xml:"http://www.orcid.org/ns/error developer-message"`
	}
	if err := xml.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatalf("bad error body: %v", err)
	}
	if e.Code != code {
		t.Errorf("expected error-code %d, got %d (%s)", code, e.Code, e.Developer)
	}
	if !strings.Contains(e.Developer, want) {
		t.Errorf("expected the developer message to contain %q, got %q", want, e.Developer)
	}
}

func TestThesisLifecycle(t *testing.T) {
	resetWorks(t)
	putCode := postWork(t, "application/vnd.orcid+xml", thesisXML)

	work := getWork(t, putCode)
	if work.PutCode == nil || *work.PutCode != putCode {
		t.Errorf("expected put-code %d, got %v", putCode, work.PutCode)
	}
	if got := work.Title.Title.Value; got != "Rivers of the Valley: A Hydrological History" {
		t.Errorf("unexpected title %q", got)
	}
	if work.Type != "dissertation-thesis" || work.Visibility != "public" || work.CreatedDate == nil {
		t.Errorf("unexpected type %q, visibility %q or created date %v", work.Type, work.Visibility, work.CreatedDate)
	}
	if work.Source == nil || work.Source.SourceClientId == nil || work.Source.SourceClientId.Path != apiClientID {
		t.Errorf("expected the API client as source, got %+v", work.Source)
	}
	if id := work.ExternalIds.ExternalIds[0]; id.Type != "handle" || id.Value != "1794/12345" {
		t.Errorf("unexpected external ID %+v", id)
	}
	if got := work.Contributors.Contributors[0].CreditName.Value; got != "Garcia, Sofia" {
		t.Errorf("unexpected contributor %q", got)
	}

	// The thesis shows up in /works, grouped under its handle, and in /record.
	works := getJSON(t, "/v3.0/"+sofia+"/works")
	if got := jsonAt(works, "group", 1, "work-summary", 0, "put-code"); got != float64(putCode) {
		t.Errorf("works: expected the thesis as the second group, got put-code %#v", got)
	}
	if got := jsonAt(works, "group", 1, "external-ids", "external-id", 0, "external-id-value"); got != "1794/12345" {
		t.Errorf("works: expected the group to list the handle, got %#v", got)
	}
	record := getJSON(t, "/v3.0/"+sofia+"/record")
	if got := jsonAt(record, "activities-summary", "works", "group", 1, "work-summary", 0, "type"); got != "dissertation-thesis" {
		t.Errorf("record: expected the thesis, got type %#v", got)
	}

	// DSpace updates with the put-code in the body as well as the URL.
	updated := strings.Replace(thesisXML, "<work:work ", fmt.Sprintf(`<work:work put-code="%d" `, putCode), 1)
	updated = strings.Replace(updated, "Rivers of the Valley", "Streams of the Valley", 1)
	w := sendWork(t, "PUT", fmt.Sprintf("/v3.0/%s/work/%d", sofia, putCode), "application/vnd.orcid+xml", updated)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	assertORCIDXML(t, w.Body.Bytes(), "http://www.orcid.org/ns/work", "work")
	after := getWork(t, putCode)
	if !strings.HasPrefix(after.Title.Title.Value, "Streams") {
		t.Errorf("PUT: expected the new title, got %q", after.Title.Title.Value)
	}
	if *after.CreatedDate != *work.CreatedDate || *after.Source.SourceClientId != *work.Source.SourceClientId {
		t.Errorf("PUT: created date or source changed: %v %+v", after.CreatedDate, after.Source)
	}

	w = sendWork(t, "DELETE", fmt.Sprintf("/v3.0/%s/work/%d", sofia, putCode), "", "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("DELETE: expected 204, got %d", w.Code)
	}
	w = sendWork(t, "GET", fmt.Sprintf("/v3.0/%s/work/%d", sofia, putCode), "", "")
	assertWorkError(t, w, http.StatusNotFound, 9016, "not found")
	// DSpace counts a 404 on DELETE as already deleted.
	w = sendWork(t, "DELETE", fmt.Sprintf("/v3.0/%s/work/%d", sofia, putCode), "", "")
	assertWorkError(t, w, http.StatusNotFound, 9016, "not found")
}

func TestPostWorkJSON(t *testing.T) {
	resetWorks(t)
	sample, err := os.ReadFile("models/testdata/work-write.json")
	if err != nil {
		t.Fatal(err)
	}
	putCode := postWork(t, "application/vnd.orcid+json", string(sample))

	req := httptest.NewRequest("GET", fmt.Sprintf("/v3.0/%s/work/%d", sofia, putCode), nil)
	req.Header.Set("Accept", "application/vnd.orcid+json")
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)
	var work map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &work); err != nil {
		t.Fatalf("expected JSON, got %q: %v", w.Body.String(), err)
	}
	if got := jsonAt(work, "title", "title", "value"); got != "Work Title" {
		t.Errorf("unexpected title %#v", got)
	}
	// ORCID takes contributor emails but never returns them.
	if got := jsonAt(work, "contributors", "contributor", 0, "contributor-email"); got != nil {
		t.Errorf("expected no contributor email, got %#v", got)
	}

	// Errors come back as JSON when JSON is asked for.
	req = httptest.NewRequest("POST", "/v3.0/"+sofia+"/work", strings.NewReader(`{"type":"journal-article"}`))
	req.Header.Set("Content-Type", "application/vnd.orcid+json")
	req.Header.Set("Accept", "application/vnd.orcid+json")
	w = httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)
	var e map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || w.Code != http.StatusBadRequest || e["error-code"] != float64(9022) {
		t.Errorf("expected a JSON 400 with error-code 9022, got %d %s", w.Code, w.Body.String())
	}
}

func TestPostWorkValidation(t *testing.T) {
	resetWorks(t)
	replace := func(old, new string) func(string) string {
		if !strings.Contains(thesisXML, old) {
			t.Fatalf("test setup: %q is not in the thesis XML", old)
		}
		return func(s string) string { return strings.Replace(s, old, new, 1) }
	}
	both := func(a, b func(string) string) func(string) string {
		return func(s string) string { return b(a(s)) }
	}
	externalIDs := thesisXML[strings.Index(thesisXML, "<common:external-ids>"):strings.Index(thesisXML, "<common:url>")]
	title := thesisXML[strings.Index(thesisXML, "<work:title>"):strings.Index(thesisXML, "<work:short-description>")]
	month := "<common:month>06</common:month>"

	tests := []struct {
		name   string
		edit   func(string) string
		status int
		code   int
		want   string
	}{
		{"put-code on POST", replace("<work:work ", `<work:work put-code="5" `), 400, 9024, "Put-code is included"},
		{"no title", replace(title, ""), 400, 9022, "a title is required"},
		{"blank title", replace("Rivers of the Valley: A Hydrological History", "  "), 400, 9022, "a title is required"},
		{"no type", replace("dissertation-thesis", ""), 400, 9037, "Invalid work type"},
		{"pre-2023 dissertation type", replace("dissertation-thesis", "dissertation"), 400, 9051, `renamed "dissertation" to "dissertation-thesis"`},
		{"unknown type", replace("dissertation-thesis", "thesis"), 400, 9051, "invalid value 'thesis'"},
		{"no external IDs", replace(externalIDs, ""), 400, 9023, "an external identifier is required"},
		{"no self external ID", replace(">self<", ">part-of<"), 400, 9023, "'self' relationship is required"},
		{"unknown external ID type", replace(">handle<", ">hdl<"), 400, 9023, `unknown external-id-type "hdl"`},
		{"blank external ID value", replace("1794/12345</common:external-id-value>", "</common:external-id-value>"), 400, 9023, "no external-id-value"},
		{"unknown relationship", replace(">self<", ">same-as<"), 400, 9051, "invalid value 'same-as'"},
		{"year before the schema allows", replace(">2024<", ">1895<"), 400, 9001, "outside the schema's range"},
		{"two-digit year", replace(">2024<", ">24<"), 400, 9020, "four digits"},
		{"one-digit month", replace(">06<", ">6<"), 400, 9020, "two digits"},
		{"month 13", replace(">06<", ">13<"), 400, 9001, "outside the schema's range"},
		{"February 30th", both(replace(">06<", ">02<"), replace(">14<", ">30<")), 400, 9049, "Invalid date: 2024-02-30"},
		{"day without month", replace(month, ""), 400, 9020, "specify a month element"},
		{"abstract too long", replace("A study of rivers.", strings.Repeat("x", 5001)), 400, 9001, "short-description is 5001 characters long"},
		{"empty credit name", replace("Garcia, Sofia", ""), 400, 9020, "credit name"},
		{"bad contributor sequence", replace(">first<", ">second<"), 400, 9051, "invalid value 'second'"},
		{"lowercase country", replace("<common:language-code>en</common:language-code>", "<common:language-code>en</common:language-code><common:country>us</common:country>"), 400, 9051, "Iso3166Country"},
		{"root without a namespace", replace(`<work:work xmlns:common="http://www.orcid.org/ns/common" xmlns:work="http://www.orcid.org/ns/work">`, `<work xmlns:common="http://www.orcid.org/ns/common" xmlns:work="http://www.orcid.org/ns/work">`), 400, 9001, "Full validation error"},
		{"not XML", func(string) string { return "title: Rivers" }, 400, 9001, "Full validation error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sendWork(t, "POST", "/v3.0/"+sofia+"/work", "application/vnd.orcid+xml", tt.edit(thesisXML))
			assertWorkError(t, w, tt.status, tt.code, tt.want)
		})
	}

	t.Run("unsupported content type", func(t *testing.T) {
		w := sendWork(t, "POST", "/v3.0/"+sofia+"/work", "text/plain", thesisXML)
		if w.Code != http.StatusUnsupportedMediaType {
			t.Errorf("expected 415, got %d", w.Code)
		}
	})
	t.Run("unknown ORCID iD", func(t *testing.T) {
		w := sendWork(t, "POST", "/v3.0/9999-9999-9999-9999/work", "application/vnd.orcid+xml", thesisXML)
		assertWorkError(t, w, http.StatusNotFound, 9016, "not found")
	})

	storeMutex.RLock()
	defer storeMutex.RUnlock()
	if n := len(workStore[sofia]); n != 1 {
		t.Errorf("expected refused works not to be stored, but Sofia has %d works", n)
	}
}

func TestDuplicateWorks(t *testing.T) {
	resetWorks(t)
	first := postWork(t, "application/vnd.orcid+xml", thesisXML)

	// Same handle with a stray space: ORCID matches normalized identifiers.
	again := strings.Replace(thesisXML, "Rivers of the Valley", "Another Title", 1)
	again = strings.Replace(again, "1794/12345", "1794/12345 ", 1)
	w := sendWork(t, "POST", "/v3.0/"+sofia+"/work", "application/vnd.orcid+xml", again)
	assertWorkError(t, w, http.StatusConflict, 9021, fmt.Sprintf("put-code %d", first))

	// Moving a second work onto the first one's handle is refused too.
	second := postWork(t, "application/vnd.orcid+xml", strings.Replace(thesisXML, "1794/12345", "1794/99999", 1))
	moved := strings.Replace(thesisXML, "<work:work ", fmt.Sprintf(`<work:work put-code="%d" `, second), 1)
	w = sendWork(t, "PUT", fmt.Sprintf("/v3.0/%s/work/%d", sofia, second), "application/vnd.orcid+xml", moved)
	assertWorkError(t, w, http.StatusConflict, 9021, fmt.Sprintf("put-code %d", first))

	// Updating a work with its own identifiers is not a duplicate.
	same := strings.Replace(thesisXML, "<work:work ", fmt.Sprintf(`<work:work put-code="%d" `, first), 1)
	if w := sendWork(t, "PUT", fmt.Sprintf("/v3.0/%s/work/%d", sofia, first), "application/vnd.orcid+xml", same); w.Code != http.StatusOK {
		t.Errorf("PUT of a work's own identifiers: expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestWorksGroupAcrossSources checks that a work the person added themselves
// doesn't block the client from adding the same identifier, and that ORCID's
// grouping puts the two together.
func TestWorksGroupAcrossSources(t *testing.T) {
	resetWorks(t)
	own := seedWork(sofia)
	putCode := int64(555)
	own.PutCode = &putCode
	own.ExternalIds = &models.ExternalIds{ExternalIds: []*models.ExternalId{
		{Type: "handle", Value: "1794/12345", Relationship: "self"},
	}}
	storeMutex.Lock()
	workStore[sofia] = append(workStore[sofia], own)
	storeMutex.Unlock()

	added := postWork(t, "application/vnd.orcid+xml", thesisXML)

	works := getJSON(t, "/v3.0/"+sofia+"/works")
	groups, _ := jsonAt(works, "group").([]any)
	if len(groups) != 2 {
		t.Fatalf("expected the seeded work's group and one handle group, got %d groups", len(groups))
	}
	if a, b := jsonAt(works, "group", 1, "work-summary", 0, "put-code"), jsonAt(works, "group", 1, "work-summary", 1, "put-code"); a != float64(555) || b != float64(added) {
		t.Errorf("expected put-codes 555 and %d in the handle group, got %#v and %#v", added, a, b)
	}
	if ids, _ := jsonAt(works, "group", 1, "external-ids", "external-id").([]any); len(ids) != 1 {
		t.Errorf("expected the group to list the shared handle once, got %#v", ids)
	}
}

func TestPutAndDeleteWorkRules(t *testing.T) {
	resetWorks(t)
	putCode := postWork(t, "application/vnd.orcid+xml", thesisXML)
	path := fmt.Sprintf("/v3.0/%s/work/%d", sofia, putCode)
	withPutCode := func(n int64) string {
		return strings.Replace(thesisXML, "<work:work ", fmt.Sprintf(`<work:work put-code="%d" `, n), 1)
	}

	w := sendWork(t, "PUT", path, "application/vnd.orcid+xml", thesisXML)
	assertWorkError(t, w, http.StatusBadRequest, 9019, fmt.Sprintf("in the URL was %d whereas the one in the body was null", putCode))

	w = sendWork(t, "PUT", path, "application/vnd.orcid+xml", withPutCode(putCode+1))
	assertWorkError(t, w, http.StatusBadRequest, 9019, fmt.Sprintf("in the body was %d", putCode+1))

	w = sendWork(t, "PUT", "/v3.0/"+sofia+"/work/777", "application/vnd.orcid+xml", withPutCode(777))
	assertWorkError(t, w, http.StatusNotFound, 9016, "not found")

	w = sendWork(t, "PUT", "/v3.0/"+sofia+"/work/abc", "application/vnd.orcid+xml", thesisXML)
	assertWorkError(t, w, http.StatusBadRequest, 9034, "put code provided is not valid")

	private := strings.Replace(withPutCode(putCode), "<work:work ", `<work:work visibility="private" `, 1)
	w = sendWork(t, "PUT", path, "application/vnd.orcid+xml", private)
	assertWorkError(t, w, http.StatusForbidden, 9035, "visibility")

	// The seeded work was added by the person, not by this client.
	w = sendWork(t, "PUT", "/v3.0/"+sofia+"/work/123456", "application/vnd.orcid+xml", withPutCode(123456))
	assertWorkError(t, w, http.StatusForbidden, 9010, "not the source")
	w = sendWork(t, "DELETE", "/v3.0/"+sofia+"/work/123456", "", "")
	assertWorkError(t, w, http.StatusForbidden, 9010, "not the source")
	getWork(t, 123456)
}

func TestWorksArePerPerson(t *testing.T) {
	resetWorks(t)
	putCode := postWork(t, "application/vnd.orcid+xml", thesisXML)
	w := sendWork(t, "GET", fmt.Sprintf("/v3.0/0000-0002-1001-2002/work/%d", putCode), "", "")
	assertWorkError(t, w, http.StatusNotFound, 9016, "not found")
	john := getJSON(t, "/v3.0/0000-0002-1001-2002/works")
	if groups, _ := jsonAt(john, "group").([]any); len(groups) != 1 {
		t.Errorf("expected John to have only his seeded work, got %d groups", len(groups))
	}
}
