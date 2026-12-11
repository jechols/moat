package models

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"strings"
	"testing"
)

func TestWorkRoundTrip(t *testing.T) {
	// work-full.xml is ORCID's read sample (with put-code, dates and source);
	// work-write.xml is its write sample, as a client would POST it.
	for _, file := range []string{"testdata/work-full.xml", "testdata/work-write.xml"} {
		t.Run(file, func(t *testing.T) {
			xmlRoundTrip(t, file, &Work{})
		})
	}
}

func TestWorkJSONRoundTrip(t *testing.T) {
	for _, file := range []string{"testdata/work-write.json", "testdata/work-write-credit-roles.json"} {
		t.Run(file, func(t *testing.T) {
			original, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("Failed to read test file: %v", err)
			}
			var w Work
			if err := json.Unmarshal(original, &w); err != nil {
				t.Fatalf("Failed to unmarshal %s: %v", file, err)
			}
			generated, err := json.Marshal(w)
			if err != nil {
				t.Fatalf("Failed to marshal %s: %v", file, err)
			}
			// ORCID's sample has a stray "external-id-normalized-error": null,
			// which assertJSONEqual drops along with other nulls.
			if err := assertJSONEqual(original, generated); err != nil {
				t.Errorf("JSON round-trip of %s failed: %v", file, err)
			}
		})
	}
}

// TestWorkEmptyContributorEmail checks that an empty contributor-email tag is
// kept apart from a missing one, since ORCID refuses empty tags.
func TestWorkEmptyContributorEmail(t *testing.T) {
	const doc = `<work:work xmlns:work="http://www.orcid.org/ns/work">
		<work:contributors>
			<work:contributor><work:contributor-email/></work:contributor>
			<work:contributor></work:contributor>
		</work:contributors>
	</work:work>`
	var w Work
	if err := xml.NewDecoder(strings.NewReader(doc)).Decode(&w); err != nil {
		t.Fatal(err)
	}
	contributors := w.Contributors.Contributors
	if len(contributors) != 2 {
		t.Fatalf("got %d contributors, want 2", len(contributors))
	}
	if e := contributors[0].ContributorEmail; e == nil || *e != "" {
		t.Errorf("empty tag: ContributorEmail = %v, want pointer to empty string", e)
	}
	if e := contributors[1].ContributorEmail; e != nil {
		t.Errorf("missing tag: ContributorEmail = %q, want nil", *e)
	}
}
