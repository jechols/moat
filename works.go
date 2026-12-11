package main

// Work endpoints. Works live in memory, per seeded person, so a client that
// POSTs a work sees it in /works, /record and /work/{putCode}, and can update
// or delete it. Nothing survives a restart.
//
// Incoming works are checked the way ORCID's member API checks them
// (ActivityValidator and ExternalIDValidator in ORCID-Source, plus the limits
// in common-3.0.xsd), and refused with ORCID's status codes and numbered
// error codes. The developer messages follow ORCID's where they are known,
// with more detail where that helps someone testing a client.

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"moat/models"
)

// apiClientID is the client every API write is credited to. MOAT doesn't
// track which client a token was issued to, so all writes share one source.
const apiClientID = "APP-MOAT000000000000"

var apiClientSource = &models.Source{
	SourceClientId: &models.OrcidId{
		Uri:  "https://orcid.org/client/" + apiClientID,
		Path: apiClientID,
		Host: "orcid.org",
	},
	SourceName: &models.SourceName{Value: "MOAT API client"},
}

// workStore holds each seeded person's works, oldest first; storeMutex
// guards it. A stored work is never changed: an update stores a new one in
// its place, so handlers can encode a work after releasing the lock.
var workStore map[string][]*models.Work

// seedWorkStore resets workStore to each seeded person's one starting work.
func seedWorkStore() {
	storeMutex.Lock()
	defer storeMutex.Unlock()
	workStore = make(map[string][]*models.Work)
	for _, p := range seedPeople {
		workStore[p.orcid] = []*models.Work{seedWork(p.orcid)}
	}
}

// seedWork is the work each seeded person starts with. Its source is the
// person, as if they had added it on orcid.org, so API clients can read it
// but get ORCID's 403 if they try to change or delete it.
func seedWork(orcid string) *models.Work {
	now := models.NewDate(time.Now())
	putCode := int64(123456)
	return &models.Work{
		PutCode:          &putCode,
		Path:             fmt.Sprintf("/%s/work/%d", orcid, putCode),
		Visibility:       "public",
		CreatedDate:      now,
		LastModifiedDate: now,
		Source:           personSource(orcid),
		Title:            &models.WorkTitle{Title: &models.Value{Value: "Mock Paper Title"}},
		Type:             "journal-article",
		PublicationDate:  &models.FuzzyDate{Year: &models.Value{Value: "2023"}},
	}
}

// apiError is an ORCID error response: an HTTP status, one of ORCID's
// numbered error codes (listed in api_en.properties in ORCID-Source), and a
// message.
type apiError struct {
	status, code int
	message      string
}

func (e *apiError) write(w http.ResponseWriter, r *http.Request) {
	writeErrorCode(w, r, e.status, e.code, e.message)
}

func badRequest(code int, format string, args ...any) *apiError {
	return &apiError{http.StatusBadRequest, code, fmt.Sprintf(format, args...)}
}

// schemaError is ORCID's answer to a body that doesn't parse or breaks a
// rule in the XSD.
func schemaError(format string, args ...any) *apiError {
	return badRequest(9001, "There is an issue with your data or the API endpoint, and the request cannot be processed. Full validation error: "+format, args...)
}

var (
	errWorkNotFound = &apiError{http.StatusNotFound, 9016, "The resource was not found."}
	errNotSource    = &apiError{http.StatusForbidden, 9010, "You are not the source of the work, so you are not allowed to update it."}
)

// --- Handlers ---

func handleGetWorks(w http.ResponseWriter, r *http.Request) {
	if lookupRecord(w, r) != nil {
		writeResponse(w, r, worksSummary(r.PathValue("orcid")))
	}
}

func handleGetWork(w http.ResponseWriter, r *http.Request) {
	if lookupRecord(w, r) == nil {
		return
	}
	putCode, apiErr := pathPutCode(r)
	if apiErr != nil {
		apiErr.write(w, r)
		return
	}

	storeMutex.RLock()
	_, work := findWork(r.PathValue("orcid"), putCode)
	storeMutex.RUnlock()

	if work == nil {
		errWorkNotFound.write(w, r)
		return
	}
	writeResponse(w, r, work)
}

// handlePostWork adds a work and answers like ORCID: 201 Created, no body,
// and the new work's URL in the Location header.
func handlePostWork(w http.ResponseWriter, r *http.Request) {
	if lookupRecord(w, r) == nil {
		return
	}
	orcid := r.PathValue("orcid")

	work, apiErr := readWork(r)
	if apiErr == nil && work.PutCode != nil {
		apiErr = badRequest(9024, "Put-code is included when not expected. When posting new activities, the put code should be omitted.")
	}
	if apiErr == nil {
		apiErr = validateWork(work)
	}
	if apiErr != nil {
		apiErr.write(w, r)
		return
	}

	storeMutex.Lock()
	if dup := findDuplicate(workStore[orcid], work); dup != nil {
		storeMutex.Unlock()
		duplicateError(dup).write(w, r)
		return
	}
	putCode := newPutCode(workStore[orcid])
	now := models.NewDate(time.Now())
	work.PutCode = &putCode
	work.Path = fmt.Sprintf("/%s/work/%d", orcid, putCode)
	// For a claimed record ORCID ignores the visibility sent and uses the
	// person's default, which for every seeded person is public.
	work.Visibility = "public"
	work.CreatedDate = now
	work.LastModifiedDate = now
	work.Source = apiClientSource
	dropContributorEmails(work)
	workStore[orcid] = append(workStore[orcid], work)
	storeMutex.Unlock()

	writeCreated(w, r, "work", putCode)
}

// handlePutWork replaces a work this client added, and answers like ORCID:
// 200 with the updated work.
func handlePutWork(w http.ResponseWriter, r *http.Request) {
	if lookupRecord(w, r) == nil {
		return
	}
	orcid := r.PathValue("orcid")

	putCode, apiErr := pathPutCode(r)
	var work *models.Work
	if apiErr == nil {
		work, apiErr = readWork(r)
	}
	if apiErr == nil && (work.PutCode == nil || *work.PutCode != putCode) {
		body := "null"
		if work.PutCode != nil {
			body = strconv.FormatInt(*work.PutCode, 10)
		}
		apiErr = badRequest(9019, "The put code in the URL was %d whereas the one in the body was %s.", putCode, body)
	}
	if apiErr == nil {
		apiErr = validateWork(work)
	}
	if apiErr != nil {
		apiErr.write(w, r)
		return
	}

	storeMutex.Lock()
	i, old := findWork(orcid, putCode)
	switch {
	case old == nil:
		apiErr = errWorkNotFound
	case !isAPIClientWork(old):
		apiErr = errNotSource
	case work.Visibility != "" && work.Visibility != old.Visibility:
		apiErr = &apiError{http.StatusForbidden, 9035, fmt.Sprintf(
			"The visibility of an item can't be changed by an API client: the work is %q and the request asked for %q.",
			old.Visibility, work.Visibility)}
	default:
		others := slices.Delete(slices.Clone(workStore[orcid]), i, i+1)
		if dup := findDuplicate(others, work); dup != nil {
			apiErr = duplicateError(dup)
		}
	}
	if apiErr != nil {
		storeMutex.Unlock()
		apiErr.write(w, r)
		return
	}
	work.Path = old.Path
	work.Visibility = old.Visibility
	work.CreatedDate = old.CreatedDate
	work.LastModifiedDate = models.NewDate(time.Now())
	work.Source = old.Source
	dropContributorEmails(work)
	workStore[orcid][i] = work
	storeMutex.Unlock()

	writeResponse(w, r, work)
}

// handleDeleteWork removes a work this client added, and answers like ORCID:
// 204 No Content.
func handleDeleteWork(w http.ResponseWriter, r *http.Request) {
	if lookupRecord(w, r) == nil {
		return
	}
	orcid := r.PathValue("orcid")
	putCode, apiErr := pathPutCode(r)
	if apiErr != nil {
		apiErr.write(w, r)
		return
	}

	storeMutex.Lock()
	i, work := findWork(orcid, putCode)
	switch {
	case work == nil:
		apiErr = errWorkNotFound
	case !isAPIClientWork(work):
		apiErr = errNotSource
	default:
		workStore[orcid] = slices.Delete(workStore[orcid], i, i+1)
	}
	storeMutex.Unlock()

	if apiErr != nil {
		apiErr.write(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Store helpers (the caller holds storeMutex) ---

// findWork returns the index and work with this put-code, or -1 and nil.
func findWork(orcid string, putCode int64) (int, *models.Work) {
	for i, work := range workStore[orcid] {
		if work.PutCode != nil && *work.PutCode == putCode {
			return i, work
		}
	}
	return -1, nil
}

// newPutCode picks an unused random put-code. Random rather than counting
// up, so put-codes a client saved before a restart are unlikely to name a
// different work afterwards.
func newPutCode(works []*models.Work) int64 {
	for {
		putCode := rand.Int63n(900_000_000) + 100_000_000
		if !slices.ContainsFunc(works, func(w *models.Work) bool { return *w.PutCode == putCode }) {
			return putCode
		}
	}
}

func isAPIClientWork(work *models.Work) bool {
	return work.Source != nil && work.Source.SourceClientId != nil && work.Source.SourceClientId.Path == apiClientID
}

// selfIDKeys are a work's external IDs with relationship "self", as
// "type:value" with the value trimmed and lowercased. ORCID normalizes each
// identifier type in its own way; lowercasing is a simple stand-in.
func selfIDKeys(work *models.Work) []string {
	var keys []string
	if work.ExternalIds == nil {
		return nil
	}
	for _, id := range work.ExternalIds.ExternalIds {
		if id.Relationship == "self" {
			keys = append(keys, id.Type+":"+strings.ToLower(strings.TrimSpace(id.Value)))
		}
	}
	return keys
}

// findDuplicate returns the work, among those this client added, that shares
// a "self" external ID with work: what ORCID refuses as a duplicate.
func findDuplicate(works []*models.Work, work *models.Work) *models.Work {
	keys := selfIDKeys(work)
	for _, existing := range works {
		if !isAPIClientWork(existing) {
			continue
		}
		for _, key := range selfIDKeys(existing) {
			if slices.Contains(keys, key) {
				return existing
			}
		}
	}
	return nil
}

func duplicateError(dup *models.Work) *apiError {
	return &apiError{http.StatusConflict, 9021, fmt.Sprintf(
		"You have already added this activity (matched by external identifiers), please see element with put-code %d. If you are trying to edit the item, please use PUT instead of POST.",
		*dup.PutCode)}
}

// dropContributorEmails removes contributor emails, which ORCID accepts but
// never returns when reading a work.
func dropContributorEmails(work *models.Work) {
	if work.Contributors == nil {
		return
	}
	for _, c := range work.Contributors.Contributors {
		c.ContributorEmail = nil
	}
}

// worksSummary builds the works section of a person's record. ORCID groups
// works that share a "self" external ID; each group lists those IDs.
func worksSummary(orcid string) *models.Works {
	storeMutex.RLock()
	defer storeMutex.RUnlock()

	works := &models.Works{Path: "/" + orcid + "/works"}
	var groupKeys [][]string
	for _, work := range workStore[orcid] {
		keys := selfIDKeys(work)
		g := slices.IndexFunc(groupKeys, func(gk []string) bool {
			return slices.ContainsFunc(keys, func(k string) bool { return slices.Contains(gk, k) })
		})
		if g < 0 {
			g = len(works.Groups)
			groupKeys = append(groupKeys, nil)
			works.Groups = append(works.Groups, &models.WorkGroup{ExternalIds: &models.ExternalIds{}})
		}
		group := works.Groups[g]
		if work.ExternalIds != nil {
			for _, id := range work.ExternalIds.ExternalIds {
				key := id.Type + ":" + strings.ToLower(strings.TrimSpace(id.Value))
				if id.Relationship == "self" && !slices.Contains(groupKeys[g], key) {
					groupKeys[g] = append(groupKeys[g], key)
					group.ExternalIds.ExternalIds = append(group.ExternalIds.ExternalIds, id)
				}
			}
		}
		group.LastModifiedDate = laterDate(group.LastModifiedDate, work.LastModifiedDate)
		works.LastModifiedDate = laterDate(works.LastModifiedDate, work.LastModifiedDate)
		group.Summaries = append(group.Summaries, &models.WorkSummary{
			PutCode:          work.PutCode,
			Path:             work.Path,
			Visibility:       work.Visibility,
			DisplayIndex:     "0",
			CreatedDate:      work.CreatedDate,
			LastModifiedDate: work.LastModifiedDate,
			Source:           work.Source,
			Title:            work.Title,
			ExternalIds:      work.ExternalIds,
			Url:              work.Url,
			Type:             work.Type,
			PublicationDate:  work.PublicationDate,
			JournalTitle:     work.JournalTitle,
		})
	}
	return works
}

// laterDate returns whichever date is later, ignoring nil or unparsable ones.
func laterDate(a, b *models.Date) *models.Date {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	ta, errA := a.Time()
	tb, errB := b.Time()
	if errB != nil || (errA == nil && !tb.After(ta)) {
		return a
	}
	return b
}

// --- Reading and validating a work ---

func pathPutCode(r *http.Request) (int64, *apiError) {
	putCode, err := strconv.ParseInt(r.PathValue("putCode"), 10, 64)
	if err != nil || putCode <= 0 {
		return 0, badRequest(9034, "The put code provided is not valid.")
	}
	return putCode, nil
}

// readWork decodes a work from the request body: JSON for a JSON
// Content-Type, otherwise XML (DSpace sends application/vnd.orcid+xml).
func readWork(r *http.Request) (*models.Work, *apiError) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, schemaError("reading the request body: %v", err)
	}
	mediaType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))

	var work models.Work
	switch {
	case strings.HasSuffix(mediaType, "/json") || strings.HasSuffix(mediaType, "+json"):
		err = json.Unmarshal(body, &work)
	case mediaType == "" || strings.HasSuffix(mediaType, "/xml") || strings.HasSuffix(mediaType, "+xml"):
		err = xml.Unmarshal(body, &work)
	default:
		return nil, &apiError{http.StatusUnsupportedMediaType, 0, fmt.Sprintf(
			"Content-Type %q isn't supported; send application/vnd.orcid+xml or application/vnd.orcid+json.", mediaType)}
	}
	if err != nil {
		return nil, schemaError("%v", err)
	}
	return &work, nil
}

// workTypes are the work types ORCID accepts (WorkType.java in
// ORCID/orcid-model). "dissertation" was renamed "dissertation-thesis".
var workTypes = []string{
	"annotation", "artistic-performance", "blog-post", "book-chapter", "book-review", "book",
	"cartographic-material", "clinical-study", "conference-abstract", "conference-output",
	"conference-paper", "conference-poster", "conference-presentation", "conference-proceedings",
	"data-management-plan", "data-set", "design", "dictionary-entry", "disclosure",
	"dissertation-thesis", "edited-book", "encyclopedia-entry", "image", "invention",
	"journal-article", "journal-issue", "learning-object", "lecture-speech", "license",
	"magazine-article", "manual", "moving-image", "musical-composition", "newsletter-article",
	"newspaper-article", "online-resource", "other", "patent", "physical-object", "preprint",
	"registered-copyright", "report", "research-technique", "research-tool", "review", "software",
	"sound", "spin-off-company", "standards-and-policy", "supervised-student-publication",
	"technical-standard", "test", "trademark", "transcription", "translation", "website",
	"working-paper", "undefined",
}

// externalIDTypes are the identifier types ORCID accepts on works, from
// https://pub.orcid.org/v3.0/identifiers.
var externalIDTypes = []string{
	"agr", "ark", "arxiv", "asin", "asin-tld", "authenticusid", "bibcode", "cba", "cgn", "cienciaiul",
	"cit", "cstr", "ctx", "dnb", "doi", "eid", "emdb", "empiar", "ethos", "grant_number", "hal",
	"handle", "hir", "isbn", "ismn", "issn", "jfm", "jstor", "k10plus", "kuid", "lccn", "lensid", "mr",
	"oclc", "ol", "osti", "other-id", "pat", "pdb", "pmc", "pmid", "ppr", "proposal-id", "raid", "rfc",
	"rrid", "source-work-id", "ssrn", "uri", "urn", "wosuid", "zbl",
}

var (
	relationships = []string{"self", "part-of", "version-of", "funded-by"}
	citationTypes = []string{
		"bibtex", "formatted-apa", "formatted-chicago", "formatted-harvard", "formatted-ieee",
		"formatted-mla", "formatted-unspecified", "formatted-vancouver", "ris",
	}
	contributorSequences = []string{"first", "additional"}
	orcidPathPattern     = regexp.MustCompile(`^\d{4}-\d{4}-\d{4}-\d{3}[\dX]$`)
	orcidURIPattern      = regexp.MustCompile(`^https?://([a-z]+\.)?orcid\.org/\d{4}-\d{4}-\d{4}-\d{3}[\dX]$`)
	countryPattern       = regexp.MustCompile(`^[A-Z]{2}$`)
)

func invalidEnum(value, enum string) *apiError {
	return badRequest(9051, "invalid value '%s' for enum '%s'", value, enum)
}

// validateWork applies ORCID's checks for a work sent by an API client. It
// doesn't check language codes, contributor roles or funded-by identifier
// types.
func validateWork(work *models.Work) *apiError {
	if err := checkWorkSchema(work); err != nil {
		return err
	}

	if work.Title == nil || work.Title.Title == nil || strings.TrimSpace(work.Title.Title.Value) == "" {
		return badRequest(9022, "Invalid activity, a title is required.")
	}
	if tt := work.Title.TranslatedTitle; tt != nil {
		if strings.TrimSpace(tt.Value) == "" && tt.LanguageCode != "" {
			return badRequest(9020, "Please specify a translated title or remove the language code.")
		}
		if strings.TrimSpace(tt.Value) != "" && tt.LanguageCode == "" {
			return badRequest(9037, "Invalid translated title -> language code: a translated title needs a language-code.")
		}
	}

	switch {
	case strings.TrimSpace(work.Type) == "":
		return badRequest(9037, "Invalid work type, valid values are: %s.", strings.Join(workTypes, ", "))
	case work.Type == "dissertation":
		e := invalidEnum(work.Type, "WorkType")
		e.message += ` (ORCID renamed "dissertation" to "dissertation-thesis")`
		return e
	case !slices.Contains(workTypes, work.Type):
		return invalidEnum(work.Type, "WorkType")
	}

	if c := work.Citation; c != nil {
		switch {
		case c.CitationType == "":
			return badRequest(9037, "Invalid citation type, valid values are: %s.", strings.Join(citationTypes, ", "))
		case !slices.Contains(citationTypes, c.CitationType):
			return invalidEnum(c.CitationType, "CitationType")
		case strings.TrimSpace(c.CitationValue) == "":
			return badRequest(9020, "Please specify a citation or remove the parent tag.")
		}
	}

	if err := validateExternalIDs(work.ExternalIds); err != nil {
		return err
	}
	if err := validatePublicationDate(work.PublicationDate); err != nil {
		return err
	}

	if work.Contributors != nil {
		for _, c := range work.Contributors.Contributors {
			if o := c.ContributorOrcid; o != nil {
				if o.Uri != "" && !orcidURIPattern.MatchString(o.Uri) {
					return badRequest(9020, "Invalid contributor URI %q.", o.Uri)
				}
				if o.Path != "" && !orcidPathPattern.MatchString(o.Path) {
					return badRequest(9020, "Invalid contributor ORCID %q.", o.Path)
				}
			}
			if c.CreditName != nil && strings.TrimSpace(c.CreditName.Value) == "" {
				return badRequest(9020, "Please specify a contributor credit name or remove the empty tag.")
			}
			if c.ContributorEmail != nil && strings.TrimSpace(*c.ContributorEmail) == "" {
				return badRequest(9020, "Please specify a contributor email or remove the empty tag.")
			}
			if a := c.ContributorAttributes; a != nil && a.Sequence != "" && !slices.Contains(contributorSequences, a.Sequence) {
				return invalidEnum(a.Sequence, "SequenceType")
			}
		}
	}

	if c := work.Country; c != nil {
		if strings.TrimSpace(c.Value) == "" {
			return badRequest(9037, "Invalid country: give an ISO 3166 country code.")
		}
		if !countryPattern.MatchString(c.Value) {
			return invalidEnum(c.Value, "Iso3166Country")
		}
	}
	return nil
}

// checkWorkSchema checks the text limits common-3.0.xsd sets on a work's
// fields. Long abstracts are the likeliest to trip them: short-description
// allows 5000 characters.
func checkWorkSchema(work *models.Work) *apiError {
	type field struct {
		name     string
		value    *string
		max      int
		nonEmpty bool
	}
	var fields []field
	if t := work.Title; t != nil {
		if t.Title != nil {
			fields = append(fields, field{"title", &t.Title.Value, 1000, false})
		}
		if t.Subtitle != nil {
			fields = append(fields, field{"subtitle", &t.Subtitle.Value, 1000, false})
		}
		if t.TranslatedTitle != nil {
			fields = append(fields, field{"translated-title", &t.TranslatedTitle.Value, 1000, false})
		}
	}
	if work.JournalTitle != nil {
		fields = append(fields, field{"journal-title", &work.JournalTitle.Value, 1000, true})
	}
	fields = append(fields, field{"short-description", &work.ShortDescription, 5000, false})
	if work.Contributors != nil {
		for _, c := range work.Contributors.Contributors {
			if c.CreditName != nil {
				fields = append(fields, field{"credit-name", &c.CreditName.Value, 150, false})
			}
		}
	}

	for _, f := range fields {
		if n := utf8.RuneCountInString(*f.value); n > f.max {
			return schemaError("%s is %d characters long, and the schema allows at most %d.", f.name, n, f.max)
		}
		if f.nonEmpty && strings.TrimSpace(*f.value) == "" {
			return schemaError("%s must not be empty.", f.name)
		}
	}
	return nil
}

// validateExternalIDs applies ORCID's rules for a work's external IDs: at
// least one, each with a known type, a value and a relationship, and at
// least one "self".
func validateExternalIDs(ids *models.ExternalIds) *apiError {
	if ids == nil || len(ids.ExternalIds) == 0 {
		return badRequest(9023, "Invalid activity, an external identifier is required.")
	}
	var problems []string
	hasSelf := false
	for _, id := range ids.ExternalIds {
		switch {
		case id.Type == "":
			problems = append(problems, "an external-id has no external-id-type")
		case !slices.Contains(externalIDTypes, id.Type):
			problems = append(problems, fmt.Sprintf("unknown external-id-type %q (see https://pub.orcid.org/v3.0/identifiers)", id.Type))
		}
		if strings.TrimSpace(id.Value) == "" {
			problems = append(problems, fmt.Sprintf("the %q external-id has no external-id-value", id.Type))
		}
		switch {
		case id.Relationship == "":
			problems = append(problems, fmt.Sprintf("the %q external-id has no external-id-relationship", id.Type))
		case !slices.Contains(relationships, id.Relationship):
			return invalidEnum(id.Relationship, "Relationship")
		case id.Relationship == "self":
			hasSelf = true
		}
	}
	if !hasSelf {
		problems = append(problems, "At least one identifier with 'self' relationship is required")
	}
	if len(problems) > 0 {
		return badRequest(9023, "Invalid activity, an external identifier is required. Full validation error: Invalid external-id: %s.", strings.Join(problems, "; "))
	}
	return nil
}

// validatePublicationDate applies ORCID's rules for a fuzzy date: a
// four-digit year, then optionally a two-digit month, then optionally a
// two-digit day, within the schema's ranges, making a real date.
func validatePublicationDate(d *models.FuzzyDate) *apiError {
	if d == nil {
		return nil
	}
	parts := []struct {
		name   string
		value  *models.Value
		digits int
		min    int
		max    int
	}{
		{"year", d.Year, 4, 1900, 2100},
		{"month", d.Month, 2, 1, 12},
		{"day", d.Day, 2, 1, 31},
	}
	layout, text := "", ""
	for i, p := range parts {
		if p.value == nil {
			for _, later := range parts[i+1:] {
				if later.value != nil {
					return badRequest(9020, "Invalid date, please specify a %s element.", p.name)
				}
			}
			break
		}
		v := strings.TrimSpace(p.value.Value)
		n, err := strconv.Atoi(v)
		if err != nil {
			return badRequest(9037, "Invalid publication date -> %s: %q is not a number.", p.name, v)
		}
		if len(v) != p.digits {
			return badRequest(9020, "Invalid %s %s, please specify a %s digits value.", p.name, v, map[int]string{2: "two", 4: "four"}[p.digits])
		}
		if n < p.min || n > p.max {
			return schemaError("publication-date %s %s is outside the schema's range of %d to %d.", p.name, v, p.min, p.max)
		}
		layout += []string{"2006", "-01", "-02"}[i]
		text += []string{"", "-", "-"}[i] + v
	}
	if layout != "" {
		if _, err := time.Parse(layout, text); err != nil {
			return &apiError{http.StatusBadRequest, 9049, fmt.Sprintf("Invalid date: %s.", text)}
		}
	}
	return nil
}
