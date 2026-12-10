package models

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ORCID's XML and JSON don't have the same shape, so these structs carry both
// xml and json tags, and a few types convert between the two styles:
//
//   - Value: element text in XML, {"value": ...} in JSON.
//   - Date: ISO 8601 text in XML, {"value": <epoch milliseconds>} in JSON.
//
// Other strings (url-name, content, email, ...) are plain in both. Which is
// which follows ORCID's samples (schema-record-3.0/samples), field by field.
//
// JSON tags follow one rule: pointers have no omitempty, so a missing object
// is null as in ORCID's JSON, while strings use omitempty so a missing one is
// left out rather than written as "".

// Value is text that ORCID's XML writes as element content and its JSON wraps
// as {"value": ...}, such as given-names or url.
type Value struct {
	Value string `xml:",chardata" json:"value"`
}

// Date is an ORCID timestamp: ISO 8601 text in XML, and an object holding
// milliseconds since the epoch in JSON.
type Date string

// dateLayouts are the timestamp forms in ORCID's XML samples. A time with no
// zone is taken as UTC.
var dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"}

// Time parses the date.
func (d Date) Time() (time.Time, error) {
	s := strings.TrimSpace(string(d))
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("models: unrecognized ORCID date %q", s)
}

// NewDate formats t the way ORCID's XML does.
func NewDate(t time.Time) *Date {
	d := Date(t.UTC().Format("2006-01-02T15:04:05.000Z"))
	return &d
}

func (d Date) MarshalJSON() ([]byte, error) {
	t, err := d.Time()
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Value int64 `json:"value"`
	}{t.UnixMilli()})
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var v struct {
		Value *int64 `json:"value"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Value != nil {
		*d = *NewDate(time.UnixMilli(*v.Value))
	}
	return nil
}

// OrcidId is ORCID's common:orcid-id type, used for orcid-identifier,
// source-orcid, source-client-id and assertion-origin-orcid.
type OrcidId struct {
	Uri  string `xml:"http://www.orcid.org/ns/common uri,omitempty" json:"uri,omitempty"`
	Path string `xml:"http://www.orcid.org/ns/common path,omitempty" json:"path,omitempty"`
	Host string `xml:"http://www.orcid.org/ns/common host,omitempty" json:"host,omitempty"`
}

// Source says who added an item to a record.
type Source struct {
	SourceOrcid             *OrcidId    `xml:"http://www.orcid.org/ns/common source-orcid" json:"source-orcid"`
	SourceClientId          *OrcidId    `xml:"http://www.orcid.org/ns/common source-client-id" json:"source-client-id"`
	SourceName              *SourceName `xml:"http://www.orcid.org/ns/common source-name" json:"source-name"`
	AssertionOriginOrcid    *OrcidId    `xml:"http://www.orcid.org/ns/common assertion-origin-orcid" json:"assertion-origin-orcid"`
	AssertionOriginClientId *OrcidId    `xml:"http://www.orcid.org/ns/common assertion-origin-client-id" json:"assertion-origin-client-id"`
	AssertionOriginName     *SourceName `xml:"http://www.orcid.org/ns/common assertion-origin-name" json:"assertion-origin-name"`
}

// SourceName is the display name of a source.
type SourceName = Value

// FuzzyDate is a date that may have only a year, or a year and month.
type FuzzyDate struct {
	Year  *Value `xml:"http://www.orcid.org/ns/common year" json:"year"`
	Month *Value `xml:"http://www.orcid.org/ns/common month" json:"month"`
	Day   *Value `xml:"http://www.orcid.org/ns/common day" json:"day"`
}

type ExternalIds struct {
	ExternalIds []*ExternalId `xml:"http://www.orcid.org/ns/common external-id" json:"external-id"`
}

type ExternalId struct {
	Type         string `xml:"http://www.orcid.org/ns/common external-id-type" json:"external-id-type,omitempty"`
	Value        string `xml:"http://www.orcid.org/ns/common external-id-value" json:"external-id-value,omitempty"`
	Url          *Value `xml:"http://www.orcid.org/ns/common external-id-url" json:"external-id-url"`
	Relationship string `xml:"http://www.orcid.org/ns/common external-id-relationship,omitempty" json:"external-id-relationship,omitempty"`
}

type Organization struct {
	Name                      string                     `xml:"http://www.orcid.org/ns/common name" json:"name,omitempty"`
	Address                   *OrganizationAddress       `xml:"http://www.orcid.org/ns/common address" json:"address"`
	DisambiguatedOrganization *DisambiguatedOrganization `xml:"http://www.orcid.org/ns/common disambiguated-organization" json:"disambiguated-organization"`
}

type OrganizationAddress struct {
	City    string `xml:"http://www.orcid.org/ns/common city" json:"city,omitempty"`
	Region  string `xml:"http://www.orcid.org/ns/common region,omitempty" json:"region,omitempty"`
	Country string `xml:"http://www.orcid.org/ns/common country" json:"country,omitempty"`
}

type DisambiguatedOrganization struct {
	Identifier string `xml:"http://www.orcid.org/ns/common disambiguated-organization-identifier" json:"disambiguated-organization-identifier,omitempty"`
	Source     string `xml:"http://www.orcid.org/ns/common disambiguation-source" json:"disambiguation-source,omitempty"`
}
