package models

import "encoding/xml"

type Person struct {
	XMLName           xml.Name `xml:"http://www.orcid.org/ns/person person" json:"-"`
	XsiSchemaLocation string   `xml:"http://www.w3.org/2001/XMLSchema-instance schemaLocation,attr,omitempty" json:"-"`
	Path              string   `xml:"path,attr,omitempty" json:"path,omitempty"`

	LastModifiedDate    *Date                `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Name                *PersonName          `xml:"http://www.orcid.org/ns/person name" json:"name"`
	OtherNames          *OtherNames          `xml:"http://www.orcid.org/ns/other-name other-names" json:"other-names"`
	Biography           *Biography           `xml:"http://www.orcid.org/ns/person biography" json:"biography"`
	ResearcherUrls      *ResearcherUrls      `xml:"http://www.orcid.org/ns/researcher-url researcher-urls" json:"researcher-urls"`
	Emails              *Emails              `xml:"http://www.orcid.org/ns/email emails" json:"emails"`
	Addresses           *Addresses           `xml:"http://www.orcid.org/ns/address addresses" json:"addresses"`
	Keywords            *Keywords            `xml:"http://www.orcid.org/ns/keyword keywords" json:"keywords"`
	ExternalIdentifiers *ExternalIdentifiers `xml:"http://www.orcid.org/ns/external-identifier external-identifiers" json:"external-identifiers"`
}

type PersonName struct {
	Visibility       string `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	Path             string `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate      *Date  `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date  `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	GivenNames       *Value `xml:"http://www.orcid.org/ns/personal-details given-names" json:"given-names"`
	FamilyName       *Value `xml:"http://www.orcid.org/ns/personal-details family-name" json:"family-name"`
	CreditName       *Value `xml:"http://www.orcid.org/ns/personal-details credit-name" json:"credit-name"`
}

type OtherNames struct {
	Path             string       `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate *Date        `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	OtherNames       []*OtherName `xml:"http://www.orcid.org/ns/other-name other-name" json:"other-name"`
}

type OtherName struct {
	Visibility       string  `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	PutCode          *int64  `xml:"put-code,attr,omitempty" json:"put-code"`
	DisplayIndex     *int64  `xml:"display-index,attr,omitempty" json:"display-index"`
	Path             string  `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate      *Date   `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date   `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source           *Source `xml:"http://www.orcid.org/ns/common source" json:"source"`
	Content          string  `xml:"http://www.orcid.org/ns/other-name content" json:"content,omitempty"`
}

type Biography struct {
	Visibility       string `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	Path             string `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate      *Date  `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date  `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Content          string `xml:"http://www.orcid.org/ns/personal-details content" json:"content,omitempty"`
}

type ResearcherUrls struct {
	Path             string           `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate *Date            `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	ResearcherUrls   []*ResearcherUrl `xml:"http://www.orcid.org/ns/researcher-url researcher-url" json:"researcher-url"`
}

type ResearcherUrl struct {
	Visibility       string  `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	PutCode          *int64  `xml:"put-code,attr,omitempty" json:"put-code"`
	DisplayIndex     *int64  `xml:"display-index,attr,omitempty" json:"display-index"`
	Path             string  `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate      *Date   `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date   `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source           *Source `xml:"http://www.orcid.org/ns/common source" json:"source"`
	UrlName          string  `xml:"http://www.orcid.org/ns/researcher-url url-name,omitempty" json:"url-name,omitempty"`
	Url              *Value  `xml:"http://www.orcid.org/ns/researcher-url url" json:"url"`
}

type Emails struct {
	Path             string   `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate *Date    `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Emails           []*Email `xml:"http://www.orcid.org/ns/email email" json:"email"`
}

// Email is one address on a record. DSpace 9.4's ORCID login takes the first
// address, but later DSpace (and other clients) only trust addresses marked
// verified and prefer the one marked primary, so mock data should set both.
type Email struct {
	Visibility       string  `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	PutCode          *int64  `xml:"put-code,attr,omitempty" json:"put-code"`
	Verified         *bool   `xml:"verified,attr,omitempty" json:"verified"`
	Primary          *bool   `xml:"primary,attr,omitempty" json:"primary"`
	Path             string  `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate      *Date   `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date   `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source           *Source `xml:"http://www.orcid.org/ns/common source" json:"source"`
	Email            string  `xml:"http://www.orcid.org/ns/email email" json:"email,omitempty"`
}

type Addresses struct {
	Path             string     `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate *Date      `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Addresses        []*Address `xml:"http://www.orcid.org/ns/address address" json:"address"`
}

type Address struct {
	Visibility       string  `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	PutCode          *int64  `xml:"put-code,attr,omitempty" json:"put-code"`
	DisplayIndex     *int64  `xml:"display-index,attr,omitempty" json:"display-index"`
	Path             string  `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate      *Date   `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date   `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source           *Source `xml:"http://www.orcid.org/ns/common source" json:"source"`
	Country          *Value  `xml:"http://www.orcid.org/ns/address country" json:"country"`
}

type Keywords struct {
	Path             string     `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate *Date      `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Keywords         []*Keyword `xml:"http://www.orcid.org/ns/keyword keyword" json:"keyword"`
}

type Keyword struct {
	Visibility       string  `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	PutCode          *int64  `xml:"put-code,attr,omitempty" json:"put-code"`
	DisplayIndex     *int64  `xml:"display-index,attr,omitempty" json:"display-index"`
	Path             string  `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate      *Date   `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate *Date   `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source           *Source `xml:"http://www.orcid.org/ns/common source" json:"source"`
	Content          string  `xml:"http://www.orcid.org/ns/keyword content" json:"content,omitempty"`
}

type ExternalIdentifiers struct {
	Path                string                `xml:"path,attr,omitempty" json:"path,omitempty"`
	LastModifiedDate    *Date                 `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	ExternalIdentifiers []*ExternalIdentifier `xml:"http://www.orcid.org/ns/external-identifier external-identifier" json:"external-identifier"`
}

type ExternalIdentifier struct {
	Visibility             string  `xml:"visibility,attr,omitempty" json:"visibility,omitempty"`
	PutCode                *int64  `xml:"put-code,attr,omitempty" json:"put-code"`
	DisplayIndex           *int64  `xml:"display-index,attr,omitempty" json:"display-index"`
	Path                   string  `xml:"path,attr,omitempty" json:"path,omitempty"`
	CreatedDate            *Date   `xml:"http://www.orcid.org/ns/common created-date" json:"created-date"`
	LastModifiedDate       *Date   `xml:"http://www.orcid.org/ns/common last-modified-date" json:"last-modified-date"`
	Source                 *Source `xml:"http://www.orcid.org/ns/common source" json:"source"`
	ExternalIdType         string  `xml:"http://www.orcid.org/ns/common external-id-type" json:"external-id-type,omitempty"`
	ExternalIdValue        string  `xml:"http://www.orcid.org/ns/common external-id-value" json:"external-id-value,omitempty"`
	ExternalIdUrl          *Value  `xml:"http://www.orcid.org/ns/common external-id-url" json:"external-id-url"`
	ExternalIdRelationship string  `xml:"http://www.orcid.org/ns/common external-id-relationship,omitempty" json:"external-id-relationship,omitempty"`
}
