package models

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"testing"
)

// unmodeledActivities are the activities-summary sections MOAT leaves out.
var unmodeledActivities = []string{
	"distinctions", "educations", "fundings", "invited-positions", "memberships",
	"peer-reviews", "qualifications", "research-resources", "services",
}

// xmlRoundTrip unmarshals an ORCID sample into v, marshals it back, and
// compares the two, leaving out any elements named in skip.
func xmlRoundTrip(t *testing.T, file string, v any, skip ...xml.Name) {
	t.Helper()
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("Failed to read test file: %v", err)
	}
	if err := xml.Unmarshal(original, v); err != nil {
		t.Fatalf("Failed to unmarshal %s: %v", file, err)
	}
	generated, err := xml.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("Failed to marshal %s: %v", file, err)
	}
	if err := assertXMLEqual(original, generated, skip...); err != nil {
		t.Errorf("XML round-trip of %s failed: %v\nGenerated XML:\n%s", file, err, generated)
	}
}

func TestWorksRoundTrip(t *testing.T) {
	xmlRoundTrip(t, "testdata/works.xml", &Works{})
}

func TestEmploymentsRoundTrip(t *testing.T) {
	xmlRoundTrip(t, "testdata/employments.xml", &Employments{})
}

func TestRecordRoundTrip(t *testing.T) {
	var skip []xml.Name
	for _, local := range unmodeledActivities {
		skip = append(skip, xml.Name{Space: "http://www.orcid.org/ns/activities", Local: local})
	}
	xmlRoundTrip(t, "testdata/record.xml", &Record{}, skip...)
}

func TestRecordJSONRoundTrip(t *testing.T) {
	original, err := os.ReadFile("testdata/record-full.json")
	if err != nil {
		t.Fatalf("Failed to read test file: %v", err)
	}
	var r Record
	if err := json.Unmarshal(original, &r); err != nil {
		t.Fatalf("Failed to unmarshal record JSON: %v", err)
	}
	generated, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("Failed to marshal record JSON: %v", err)
	}
	if err := assertJSONEqual(original, generated, unmodeledActivities...); err != nil {
		t.Errorf("JSON round-trip verification failed: %v", err)
	}
}

func TestSearchRoundTrip(t *testing.T) {
	xmlRoundTrip(t, "testdata/search.xml", &Search{})
}
