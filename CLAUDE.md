# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

MOAT (Mock ORCID API Thing) is a local mock of the ORCID API v3.0. You point an
app's ORCID OAuth login flow and basic record reads/writes at it instead of the
orcid.org sandbox. It is a mock: what matters is matching the API contract
(paths, status codes, headers, XML/JSON shapes), not real business logic.

## Hard rules

- **Never modify `go.mod`.** It pins `go 1.25.3`, and the installed toolchain
  (newer) builds it fine. Don't bump it, tidy it, or add a `toolchain` line.
- **Standard library only.** No external modules.
- **Don't use `curl`** (it's restricted here). Check behavior with the
  `httptest`-based unit tests, or with a throwaway Go program if you need to hit
  a running server.

## Commands

```bash
make                      # build bin/moat (Version injected from `git describe --tags` via -ldflags)
./bin/moat                # serve on :8080; override with MOAT_PORT (checked first) or PORT, with or without a leading ":"
MOAT_AUTO_LOGIN=0000-0001-2345-6789 ./bin/moat   # skip the login page, always sign in as this seeded person
make test                 # go test ./...
go vet ./...

go test -run 'TestHandleToken$' -v .           # one handler test
go test -run TestPersonRoundTrip -v ./models   # one model test
```

## Architecture

There are two packages: `main` (`main.go`: server, API handlers, seed data;
`oauth.go`: the login page and token endpoint) and `models` (schema-faithful
ORCID structs, for both XML and JSON).

**Routing and middleware.** `setupRouter()` uses Go 1.22+ method-and-pattern
`ServeMux` routes (`"GET /v3.0/{orcid}/record"`) with `r.PathValue(...)`. Tests
call `setupRouter()` directly and drive it with `httptest`. The single
`middleware` wrapper logs the resolved handler name (found by reflection), reads
the request body for debug logging and then puts it back, sets
`Access-Control-Allow-Origin: *`, and logs the status and duration.

**Content negotiation lives in `writeResponse`.** Paths under `/v3.0/` return
XML unless `wantsJSON` finds that the `Accept` header prefers a JSON type
(`application/json`, `application/vnd.orcid+json`, `application/orcid+json`).
All other paths return JSON. `handleToken` skips `writeResponse` and always
writes JSON; DSpace parses it strictly, so don't add fields to `TokenResponse`.
New `/v3.0/` handlers should go through `writeResponse` (or `writeError`, which
sends ORCID's `error:error` body), and their structs need both `xml` and `json`
tags. XML tags must be namespace-qualified (`xml:"http://www.orcid.org/ns/work work"`):
a prefixed tag like `xml:"work:work"` is written with no `xmlns` declaration,
which strict parsers such as JAXB reject. `assertORCIDXML` in `main_test.go`
catches that.

**Endpoints** (see `setupRouter` for the full list): `POST /oauth/token`,
`GET /oauth/authorize`, `GET /v3.0/{orcid}/record`, `GET /v3.0/{orcid}/person`,
`GET /v3.0/{orcid}/works`, `GET /v3.0/{orcid}/employments`, GET/POST/PUT/DELETE
for `work` and `employment`, and `GET /v3.0/search`.

**The OAuth flow has no passwords.** `/oauth/authorize` needs an absolute
`redirect_uri` (script schemes are refused, since it becomes a link). It shows
a login page with one link per seeded person; each link is the redirect URI
plus `code=mock-auth-code-{orcid}` and any `state`, appended to the redirect
URI's own query string. Setting `MOAT_AUTO_LOGIN` to a seeded ORCID iD skips
the page and redirects at once (MOAT won't start if it isn't seeded).
`/oauth/token` reads the person from the code (or from
`mock-refresh-token-{orcid}` for refresh grants) and answers with
`invalid_grant` for one it doesn't know. The pre-login-page fixed values
`mock-auth-code-12345` and `mock-refresh-token-67890`, and any other grant type,
mean Sofia Garcia (`0000-0001-2345-6789`). Nothing checks bearer tokens.

**Seed data.** `init()` builds a record for each of the six `seedPeople` with
`createMockRecord`. Only those ORCIDs resolve for `record`, `person`, `works`
and `employments`; any other ORCID gets a 404. The single work and employment
handlers accept any ORCID and return static bodies. As in
ORCID, POST returns 201 with no body and a `Location` ending in a random
put-code (pointing back at this server), PUT returns 200 with the item, and
DELETE returns 204. Nothing is stored:
`dataStore` is allocated but unused, so writes never show up in later reads.
Search returns one fixed result, or a 500 if `q` contains "error". Seed emails
are `verified="true"` and `primary="true"`: DSpace's ORCID login ignores
unverified emails, so without those attributes new users can't log in.

## Two model styles (there is a migration in progress)

- **`models/`**: structs that follow the real ORCID XSD, with element names
  qualified by namespace (`xml:"http://www.orcid.org/ns/person name"`), and
  `json` tags with ORCID's JSON keys. There are `Person`, `Record` (with
  preferences, history, and an `ActivitiesSummary` holding only `Works` and
  `Employments`; ORCID's other activity sections are optional and left out),
  and `Search`. Each is checked by round-trip tests: unmarshal a real ORCID
  sample from `models/testdata/`, marshal it back, and compare. XML uses
  `assertXMLEqual`, which ignores whitespace, attribute order, namespace
  prefixes and `xmlns` declarations, and can skip named elements (the record
  test skips the unmodeled activity sections). JSON uses `assertJSONEqual`
  against `record-full.json`, ORCID's full-record JSON sample; it ignores
  nulls, empty lists and objects, and ORCID's JSON-only `"transient": true`
  objects. Recent history prefers testing the marshaled output over comparing
  structs.
- **`main.go`**: the few simplified structs left: `GenericWorkResponse` and
  `GenericEmploymentResponse` (single items, built from `models` parts but
  covering only a few fields) and `OrcidError`.

To add a new schema-faithful model, follow the `Person` pattern: put the struct
in `models/`, add a real sample to `models/testdata/`, write a round-trip test,
then switch the handler over to the new struct.

**ORCID's XML and JSON differ in shape, field by field.** Check the JSON
sample, not the XML, for each field:

- `models.Value` is element text in XML but `{"value": ...}` in JSON (names,
  `url`, `country`, `journal-title`). Other strings (`url-name`, `content`,
  `email`, `department-name`) are plain in both.
- `models.Date` is ISO 8601 text in XML but `{"value": <epoch millis>}` in JSON.
- Put-codes are numbers in JSON; `display-index` is a number on person items
  but a string on activity summaries.
- `EmploymentGroup` has JSON methods because its JSON wraps summaries as
  `"summaries": [{"employment-summary": ...}]`.
- JSON tags: pointers have no `omitempty` (so a missing object is `null`, as
  in ORCID's JSON); strings use `omitempty`.

## ORCID reference material

`schema-record-3.0/` holds the official ORCID v3.0 XSDs, with read and write
samples under `samples/`. `person-3.0.xsd` at the repo root is the same as the
copy in that directory. Both are local and untracked. When they're present,
treat them as the source of truth for element names, namespaces and nesting.
