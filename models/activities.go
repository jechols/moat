package models

import (
	"encoding/json"
	"encoding/xml"
)

// ActivitiesSummary lists a record's activities. MOAT models only works and
// employments; ORCID's other sections (educations, fundings, peer reviews and
// so on) are optional in the schema and left out.
type ActivitiesSummary struct {
	XMLName          xml.Name     `xml:"http://www.orcid.org/ns/activities activities-summary" json:"-"`
	Path             string       `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate *Date        `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Employments      *Employments `xml:"http://www.orcid.org/ns/activities employments" json:"employments"`
	Works            *Works       `xml:"http://www.orcid.org/ns/activities works" json:"works"`
}

// Employments is both a section of ActivitiesSummary and the response to
// GET /v3.0/{orcid}/employments.
type Employments struct {
	XMLName           xml.Name           `xml:"http://www.orcid.org/ns/activities employments" json:"-"`
	XsiSchemaLocation string             `xml:"http://www.w3.org/2001/XMLSchema-instance schemaLocation,attr,omitempty" json:"-"`
	Path              string             `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate  *Date              `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Groups            []*EmploymentGroup `xml:"http://www.orcid.org/ns/activities affiliation-group" json:"affiliation-group"`
}

// EmploymentGroup holds summaries of one employment, grouped by external ID.
// Its XML lists employment-summary elements directly, but its JSON wraps them
// as "summaries": [{"employment-summary": {...}}], hence the JSON methods.
type EmploymentGroup struct {
	LastModifiedDate *Date                `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	ExternalIds      *ExternalIds         `xml:"http://www.orcid.org/ns/common external-ids" json:"external-ids"`
	Summaries        []*EmploymentSummary `xml:"http://www.orcid.org/ns/employment employment-summary" json:"-"`
}

type employmentSummaryJSON struct {
	Summary *EmploymentSummary `json:"employment-summary"`
}

// employmentGroupJSON is EmploymentGroup without its methods, so they can
// marshal it without recursing.
type employmentGroupJSON EmploymentGroup

func (g EmploymentGroup) MarshalJSON() ([]byte, error) {
	summaries := make([]employmentSummaryJSON, len(g.Summaries))
	for i, s := range g.Summaries {
		summaries[i].Summary = s
	}
	return json.Marshal(struct {
		employmentGroupJSON
		Summaries []employmentSummaryJSON `json:"summaries"`
	}{employmentGroupJSON(g), summaries})
}

func (g *EmploymentGroup) UnmarshalJSON(b []byte) error {
	var v struct {
		employmentGroupJSON
		Summaries []employmentSummaryJSON `json:"summaries"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*g = EmploymentGroup(v.employmentGroupJSON)
	for _, s := range v.Summaries {
		g.Summaries = append(g.Summaries, s.Summary)
	}
	return nil
}

type EmploymentSummary struct {
	PutCode          *int64        `xml:"put-code,attr,omitempty" json:"put-code"`
	Path             string        `xml:"path,attr,omitempty" json:"path,omitempty"`
	Visibility       string        `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	DisplayIndex     string        `xml:"display-index,attr,omitempty" json:"display-index,omitempty"`
	CreatedDate      *Date         `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date         `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source           *Source       `xml:"http://www.orcid.org/ns/common source" json:"source"`
	DepartmentName   string        `xml:"http://www.orcid.org/ns/common department-name,omitempty" json:"department-name,omitempty"`
	RoleTitle        string        `xml:"http://www.orcid.org/ns/common role-title,omitempty" json:"role-title,omitempty"`
	StartDate        *FuzzyDate    `xml:"http://www.orcid.org/ns/common start-date" json:"start-date"`
	EndDate          *FuzzyDate    `xml:"http://www.orcid.org/ns/common end-date" json:"end-date"`
	Organization     *Organization `xml:"http://www.orcid.org/ns/common organization" json:"organization"`
	Url              *Value        `xml:"http://www.orcid.org/ns/common url" json:"url"`
	ExternalIds      *ExternalIds  `xml:"http://www.orcid.org/ns/common external-ids" json:"external-ids"`
}

// Works is both a section of ActivitiesSummary and the response to
// GET /v3.0/{orcid}/works.
type Works struct {
	XMLName           xml.Name     `xml:"http://www.orcid.org/ns/activities works" json:"-"`
	XsiSchemaLocation string       `xml:"http://www.w3.org/2001/XMLSchema-instance schemaLocation,attr,omitempty" json:"-"`
	Path              string       `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate  *Date        `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Groups            []*WorkGroup `xml:"http://www.orcid.org/ns/activities group" json:"group"`
}

// WorkGroup holds summaries of one work, grouped by external ID.
type WorkGroup struct {
	LastModifiedDate *Date          `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	ExternalIds      *ExternalIds   `xml:"http://www.orcid.org/ns/common external-ids" json:"external-ids"`
	Summaries        []*WorkSummary `xml:"http://www.orcid.org/ns/work work-summary" json:"work-summary"`
}

type WorkSummary struct {
	PutCode          *int64       `xml:"put-code,attr,omitempty" json:"put-code"`
	Path             string       `xml:"path,attr,omitempty" json:"path,omitempty"`
	Visibility       string       `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	DisplayIndex     string       `xml:"display-index,attr,omitempty" json:"display-index,omitempty"`
	CreatedDate      *Date        `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date        `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source           *Source      `xml:"http://www.orcid.org/ns/common source" json:"source"`
	Title            *WorkTitle   `xml:"http://www.orcid.org/ns/work title" json:"title"`
	ExternalIds      *ExternalIds `xml:"http://www.orcid.org/ns/common external-ids" json:"external-ids"`
	Url              *Value       `xml:"http://www.orcid.org/ns/common url" json:"url"`
	Type             string       `xml:"http://www.orcid.org/ns/work type" json:"type,omitempty"`
	PublicationDate  *FuzzyDate   `xml:"http://www.orcid.org/ns/common publication-date" json:"publication-date"`
	JournalTitle     *Value       `xml:"http://www.orcid.org/ns/work journal-title" json:"journal-title"`
}

type WorkTitle struct {
	Title           *Value           `xml:"http://www.orcid.org/ns/common title" json:"title"`
	Subtitle        *Value           `xml:"http://www.orcid.org/ns/common subtitle" json:"subtitle"`
	TranslatedTitle *TranslatedTitle `xml:"http://www.orcid.org/ns/common translated-title" json:"translated-title"`
}

type TranslatedTitle struct {
	LanguageCode string `xml:"language-code,attr,omitempty" json:"language-code,omitempty"`
	Value        string `xml:",chardata" json:"value"`
}
