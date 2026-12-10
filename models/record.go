package models

import "encoding/xml"

// Record is a full ORCID record, the response to GET /v3.0/{orcid}/record.
type Record struct {
	XMLName           xml.Name           `xml:"http://www.orcid.org/ns/record record" json:"-"`
	XsiSchemaLocation string             `xml:"http://www.w3.org/2001/XMLSchema-instance schemaLocation,attr,omitempty" json:"-"`
	Path              string             `xml:"path,attr,omitempty" json:"path,omitempty"`
	OrcidIdentifier   *OrcidId           `xml:"http://www.orcid.org/ns/common orcid-identifier" json:"orcid-identifier"`
	Preferences       *Preferences       `xml:"http://www.orcid.org/ns/preferences preferences" json:"preferences"`
	History           *History           `xml:"http://www.orcid.org/ns/history history" json:"history"`
	Person            *Person            `xml:"http://www.orcid.org/ns/person person" json:"person"`
	ActivitiesSummary *ActivitiesSummary `xml:"http://www.orcid.org/ns/activities activities-summary" json:"activities-summary"`
}

type Preferences struct {
	Locale string `xml:"http://www.orcid.org/ns/preferences locale,omitempty" json:"locale,omitempty"`
}

// History describes how and when a record was created. ORCID's JSON has no
// visibility for it, hence json:"-".
type History struct {
	Visibility           string  `xml:"visibility,attr,omitempty" json:"-"`
	CreationMethod       string  `xml:"http://www.orcid.org/ns/history creation-method,omitempty" json:"creation-method,omitempty"`
	CompletionDate       *Date   `xml:"http://www.orcid.org/ns/history completion-date" json:"completion-date"`
	SubmissionDate       *Date   `xml:"http://www.orcid.org/ns/history submission-date" json:"submission-date"`
	LastModifiedDate     *Date   `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Claimed              *bool   `xml:"http://www.orcid.org/ns/history claimed" json:"claimed"`
	Source               *Source `xml:"http://www.orcid.org/ns/common source" json:"source"`
	DeactivationDate     *Date   `xml:"http://www.orcid.org/ns/history deactivation-date" json:"deactivation-date"`
	VerifiedEmail        *bool   `xml:"http://www.orcid.org/ns/history verified-email" json:"verified-email"`
	VerifiedPrimaryEmail *bool   `xml:"http://www.orcid.org/ns/history verified-primary-email" json:"verified-primary-email"`
}
