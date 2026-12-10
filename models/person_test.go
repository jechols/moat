package models

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestPersonRoundTrip(t *testing.T) {
	// 1. Read the original XML file
	originalData, err := os.ReadFile("testdata/person.xml")
	if err != nil {
		t.Fatalf("Failed to read test file: %v", err)
	}

	// 2. Unmarshal into the struct (p1)
	var p1 Person
	if err := xml.Unmarshal(originalData, &p1); err != nil {
		t.Fatalf("Failed to unmarshal original XML: %v", err)
	}

	// 3. Marshal p1 back to XML
	generatedData, err := xml.MarshalIndent(p1, "", "  ")
	if err != nil {
		t.Fatalf("Failed to marshal p1: %v", err)
	}

	// 4. Compare originalData and generatedData using semantic XML comparison
	if err := assertXMLEqual(originalData, generatedData); err != nil {
		t.Errorf("XML Round-trip verification failed: %v", err)
		// Output the generated XML for debugging
		t.Logf("Generated XML:\n%s", string(generatedData))
	}
}

func TestEmailsRoundTrip(t *testing.T) {
	// emails.xml is ORCID's read sample, whose addresses carry the primary,
	// verified and put-code attributes that person.xml's sample omits.
	originalData, err := os.ReadFile("testdata/emails.xml")
	if err != nil {
		t.Fatalf("Failed to read test file: %v", err)
	}

	// Emails has no XMLName of its own (Person's field tag names it), so give
	// it a root element here.
	type emailsDoc struct {
		XMLName           xml.Name `xml:"http://www.orcid.org/ns/email emails"`
		XsiSchemaLocation string   `xml:"http://www.w3.org/2001/XMLSchema-instance schemaLocation,attr,omitempty"`
		Emails
	}

	var doc emailsDoc
	if err := xml.Unmarshal(originalData, &doc); err != nil {
		t.Fatalf("Failed to unmarshal original XML: %v", err)
	}

	generatedData, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("Failed to marshal emails: %v", err)
	}

	if err := assertXMLEqual(originalData, generatedData); err != nil {
		t.Errorf("XML Round-trip verification failed: %v", err)
		t.Logf("Generated XML:\n%s", string(generatedData))
	}
}

// assertXMLEqual compares two XML byte slices for semantic equality.
// It ignores whitespace, attribute order, and namespace prefixes (by resolving them).
// Elements named in skip are left out of both documents, with their contents.
func assertXMLEqual(xml1, xml2 []byte, skip ...xml.Name) error {
	d1 := xml.NewDecoder(bytes.NewReader(xml1))
	d2 := xml.NewDecoder(bytes.NewReader(xml2))

	for {
		tok1, err1 := nextSignificantToken(d1, skip)
		tok2, err2 := nextSignificantToken(d2, skip)

		if err1 == io.EOF && err2 == io.EOF {
			return nil
		}
		if err1 == io.EOF || err2 == io.EOF {
			return fmt.Errorf("XML length mismatch: one stream ended before the other")
		}
		if err1 != nil {
			return err1
		}
		if err2 != nil {
			return err2
		}

		if !tokensEqual(tok1, tok2) {
			return fmt.Errorf("token mismatch:\nExpect: %v\nGot:    %v", tok1, tok2)
		}
	}
}

func nextSignificantToken(d *xml.Decoder, skip []xml.Name) (xml.Token, error) {
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.Comment, xml.ProcInst, xml.Directive:
			continue
		case xml.StartElement:
			if slices.Contains(skip, t.Name) {
				if err := d.Skip(); err != nil {
					return nil, err
				}
				continue
			}
			return t, nil
		case xml.CharData:
			if len(bytes.TrimSpace(t)) == 0 {
				continue
			}
			return t, nil
		default:
			return t, nil
		}
	}
}

func tokensEqual(t1, t2 xml.Token) bool {
	switch v1 := t1.(type) {
	case xml.StartElement:
		v2, ok := t2.(xml.StartElement)
		if !ok {
			return false
		}
		// Compare names (resolved namespaces)
		if v1.Name.Space != v2.Name.Space || v1.Name.Local != v2.Name.Local {
			return false
		}
		return attrsEqual(v1.Attr, v2.Attr)
	case xml.EndElement:
		v2, ok := t2.(xml.EndElement)
		if !ok {
			return false
		}
		return v1.Name.Space == v2.Name.Space && v1.Name.Local == v2.Name.Local
	case xml.CharData:
		v2, ok := t2.(xml.CharData)
		if !ok {
			return false
		}
		return string(bytes.TrimSpace(v1)) == string(bytes.TrimSpace(v2))
	default:
		return false
	}
}

func attrsEqual(attrs1, attrs2 []xml.Attr) bool {
	a1 := normalizeAttrs(attrs1)
	a2 := normalizeAttrs(attrs2)

	if len(a1) != len(a2) {
		return false
	}

	for i := range a1 {
		if a1[i].Name.Space != a2[i].Name.Space ||
			a1[i].Name.Local != a2[i].Name.Local ||
			a1[i].Value != a2[i].Value {
			return false
		}
	}
	return true
}

func normalizeAttrs(attrs []xml.Attr) []xml.Attr {
	var out []xml.Attr
	for _, a := range attrs {
		// Ignore xmlns definitions
		if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" || strings.HasPrefix(a.Name.Local, "xmlns:") {
			continue
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		key1 := out[i].Name.Space + "|" + out[i].Name.Local
		key2 := out[j].Name.Space + "|" + out[j].Name.Local
		return key1 < key2
	})
	return out
}
