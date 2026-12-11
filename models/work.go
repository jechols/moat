package models

import "encoding/xml"

// Work is one full work (work-3.0.xsd): the body of POST and PUT
// /v3.0/{orcid}/work and the response to GET /v3.0/{orcid}/work/{putCode}.
// The put-code, path, dates and source are set by the server; clients send a
// put-code only when updating.
type Work struct {
	XMLName           xml.Name          `xml:"http://www.orcid.org/ns/work work" json:"-"`
	XsiSchemaLocation string            `xml:"http://www.w3.org/2001/XMLSchema-instance schemaLocation,attr,omitempty" json:"-"`
	PutCode           *int64            `xml:"put-code,attr,omitempty" json:"put-code"`
	Path              string            `xml:"path,attr,omitempty" json:"path,omitempty"`
	Visibility        string            `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	CreatedDate       *Date             `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate  *Date             `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source            *Source           `xml:"http://www.orcid.org/ns/common source" json:"source"`
	Title             *WorkTitle        `xml:"http://www.orcid.org/ns/work title" json:"title"`
	JournalTitle      *Value            `xml:"http://www.orcid.org/ns/work journal-title" json:"journal-title"`
	ShortDescription  string            `xml:"http://www.orcid.org/ns/work short-description,omitempty" json:"short-description,omitempty"`
	Citation          *Citation         `xml:"http://www.orcid.org/ns/work citation" json:"citation"`
	Type              string            `xml:"http://www.orcid.org/ns/work type" json:"type,omitempty"`
	PublicationDate   *FuzzyDate        `xml:"http://www.orcid.org/ns/common publication-date" json:"publication-date"`
	ExternalIds       *ExternalIds      `xml:"http://www.orcid.org/ns/common external-ids" json:"external-ids"`
	Url               *Value            `xml:"http://www.orcid.org/ns/common url" json:"url"`
	Contributors      *WorkContributors `xml:"http://www.orcid.org/ns/work contributors" json:"contributors"`
	LanguageCode      string            `xml:"http://www.orcid.org/ns/common language-code,omitempty" json:"language-code,omitempty"`
	Country           *Country          `xml:"http://www.orcid.org/ns/common country" json:"country"`
}

// Citation is a work's citation and its format (bibtex, ris, formatted-apa
// and so on).
type Citation struct {
	CitationType  string `xml:"http://www.orcid.org/ns/work citation-type" json:"citation-type,omitempty"`
	CitationValue string `xml:"http://www.orcid.org/ns/work citation-value" json:"citation-value,omitempty"`
}

type WorkContributors struct {
	Contributors []*Contributor `xml:"http://www.orcid.org/ns/work contributor" json:"contributor"`
}

// Contributor is one of a work's contributors. ORCID accepts an email but
// never returns it when reading a work. ContributorEmail is a pointer so an
// empty tag can be told apart from a missing one: ORCID refuses empty tags.
type Contributor struct {
	ContributorOrcid      *OrcidId               `xml:"http://www.orcid.org/ns/common contributor-orcid" json:"contributor-orcid"`
	CreditName            *Value                 `xml:"http://www.orcid.org/ns/work credit-name" json:"credit-name"`
	ContributorEmail      *string                `xml:"http://www.orcid.org/ns/work contributor-email" json:"contributor-email"`
	ContributorAttributes *ContributorAttributes `xml:"http://www.orcid.org/ns/work contributor-attributes" json:"contributor-attributes"`
}

// ContributorAttributes holds a contributor's place in the list ("first" or
// "additional") and role (such as "author", or a CRediT role URI).
type ContributorAttributes struct {
	Sequence string `xml:"http://www.orcid.org/ns/work contributor-sequence,omitempty" json:"contributor-sequence,omitempty"`
	Role     string `xml:"http://www.orcid.org/ns/work contributor-role,omitempty" json:"contributor-role,omitempty"`
}

// Country is an ISO 3166 country code, which on a work may carry its own
// visibility.
type Country struct {
	Value      string `xml:",chardata" json:"value"`
	Visibility string `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
}
