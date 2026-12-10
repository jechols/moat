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
make test                 # go test ./...
go vet ./...

go test -run 'TestHandleToken$' -v .           # one handler test
go test -run TestPersonRoundTrip -v ./models   # one model test
```

## Architecture

There are two packages: `main` (`main.go`: server, handlers, seed data) and
`models` (schema-faithful ORCID XML structs).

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
GET/POST/PUT/DELETE for `work` and `employment`, and `GET /v3.0/search`.

**The OAuth flow is fully canned.** `/oauth/authorize` needs an absolute
`redirect_uri`. It redirects at once with a fixed `code`, plus `state` if one
was passed in, appended to any query string the redirect URI already has.
`/oauth/token` ignores its inputs and always returns the same token for Sofia
Garcia (`0000-0001-2345-6789`).

**Seed data.** `init()` builds six demo people with `createMockRecord`. Only
those ORCIDs resolve for `record` and `person`; any other ORCID gets a 404. The
work and employment handlers accept any ORCID and return static bodies. As in
ORCID, POST returns 201 with no body and a `Location` ending in a random
put-code (pointing back at this server), PUT returns 200 with the item, and
DELETE returns 204. Nothing is stored:
`dataStore` is allocated but unused, so writes never show up in later reads.
Search returns one fixed result, or a 500 if `q` contains "error". Seed emails
are `verified="true"` and `primary="true"`: DSpace's ORCID login ignores
unverified emails, so without those attributes new users can't log in.

## Two model styles (there is a migration in progress)

- **`models/`**: structs that follow the real ORCID XSD, with element names
  qualified by namespace (`xml:"http://www.orcid.org/ns/person name"`).
  `models.Person` is the only one so far, and `OrcidRecord.Person` uses it. Each
  model is checked by a round-trip test: unmarshal a real ORCID sample from
  `models/testdata/`, marshal it back, and compare with `assertXMLEqual`. That
  comparator ignores whitespace, attribute order, namespace prefixes and
  `xmlns` declarations. Recent history prefers testing the marshaled output over
  comparing structs. `models/testdata/record.xml` is a full record sample that
  no model covers yet.
- **`main.go`**: older simplified structs (`OrcidRecord`, `Activities`,
  `WorkSummary`, `SearchResponse`, `GenericWorkResponse`, and so on). The
  search, work, employment and error structs now carry ORCID namespaces, but
  they cover only a few fields. `OrcidRecord`'s root and its activities summary
  are still unnamespaced, so `/record` XML doesn't match ORCID's yet (its
  `orcid-identifier` and `person` parts do).

To add a new schema-faithful model, follow the `Person` pattern: put the struct
in `models/`, add a real sample to `models/testdata/`, write a round-trip test,
then switch the handler over to the new struct.

`models` structs have **no `json` tags**. So the JSON output for
`/person` and `/record` uses Go field names (`"GivenNames"`, plus an `XMLName`
object), not ORCID's JSON keys.

## ORCID reference material

`schema-record-3.0/` holds the official ORCID v3.0 XSDs, with read and write
samples under `samples/`. `person-3.0.xsd` at the repo root is the same as the
copy in that directory. Both are local and untracked. When they're present,
treat them as the source of truth for element names, namespaces and nesting.
