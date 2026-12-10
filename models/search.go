package models

import "encoding/xml"

// Search is the response to GET /v3.0/search.
type Search struct {
	XMLName           xml.Name        `xml:"http://www.orcid.org/ns/search search" json:"-"`
	XsiSchemaLocation string          `xml:"http://www.w3.org/2001/XMLSchema-instance schemaLocation,attr,omitempty" json:"-"`
	NumFound          int             `xml:"num-found,attr" json:"num-found"`
	Results           []*SearchResult `xml:"http://www.orcid.org/ns/search result" json:"result"`
}

type SearchResult struct {
	OrcidIdentifier *OrcidId `xml:"http://www.orcid.org/ns/common orcid-identifier" json:"orcid-identifier"`
}
