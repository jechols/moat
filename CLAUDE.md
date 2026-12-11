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

There are two packages: `main` (`main.go`: server, record/person/search
handlers, seed data; `oauth.go`: the login page and token endpoint; `works.go`:
the work store, its validation and the work handlers) and `models`
(schema-faithful ORCID structs, for both XML and JSON).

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
New `/v3.0/` handlers should go through `writeResponse` (or `writeError` /
`writeErrorCode`, which send ORCID's `error:error` body, the latter with one of
ORCID's numbered error codes), and their structs need both `xml` and `json`
tags. XML tags must be namespace-qualified (`xml:"http://www.orcid.org/ns/work work"`):
a prefixed tag like `xml:"work:work"` is written with no `xmlns` declaration,
which strict parsers such as JAXB reject. `assertORCIDXML` in `main_test.go`
catches that.

**Endpoints** (see `setupRouter` for the full list): `POST /oauth/token`,
`GET /oauth/authorize`, `POST /oauth/revoke`, `GET /v3.0/{orcid}/record`, `GET /v3.0/{orcid}/person`,
`GET /v3.0/{orcid}/works`, `GET /v3.0/{orcid}/employments`, GET/POST/PUT/DELETE
for `work` and `employment`, and `GET /v3.0/search`. DSpace also pushes to
`address`, `other-names`, `researcher-urls`, `external-identifiers`,
`keywords` and `funding`; none of those are mocked.

**The OAuth flow has no passwords.** `/oauth/authorize` needs an absolute
`redirect_uri` (script schemes are refused, since it becomes a link). It shows
a login page with one link per seeded person; each link is the redirect URI
plus `code=mock-auth-code-{orcid}` and any `state`, appended to the redirect
URI's own query string. If a `scope` was requested, the code carries it after
a dot, base64url-encoded (`credential` builds codes and tokens), so the token
can grant it: DSpace stores the token's scope on the profile, and its UI warns
when that lacks any scope it asked for. Setting `MOAT_AUTO_LOGIN` to a seeded
ORCID iD skips the page and redirects at once (MOAT won't start if it isn't
seeded). `/oauth/token` reads the person and scope from the code (or from the
refresh token, `mock-refresh-token-{orcid}[.{scope}]`, for refresh grants) and
answers with `invalid_grant` for one it doesn't know. A credential with no
scope gets `defaultScope`. The pre-login-page fixed values
`mock-auth-code-12345` and `mock-refresh-token-67890`, and any other grant type,
mean Sofia Garcia (`0000-0001-2345-6789`); other grants get the `scope` form
field they send. Nothing checks bearer tokens, so `POST /oauth/revoke`
(DSpace calls it when a profile is disconnected from ORCID) answers 200 with no
body for any token.

**Seed data.** `init()` builds a record for each of the six `seedPeople` with
`createMockRecord` (without works), and `seedWorkStore` gives each person one
work, `123456`, whose source is the person. Only those ORCIDs resolve for
`record`, `person`, `works`, `employments` and `work`; any other ORCID gets a
404. Search returns one fixed result, or a 500 if `q` contains "error". Seed
emails are `verified="true"` and `primary="true"`. DSpace 9.4's ORCID login
takes the first email whatever its flags, but DSpace after 9.x (main) ignores
unverified emails, so without those attributes new users couldn't log in.

**Works are stored; employments aren't.** `workStore` (in `works.go`) holds
each person's works in memory, guarded by `storeMutex`; `/works` and `/record`
build their works section from it on each request, grouping works that share a
`self` external ID. Stored works are never mutated (PUT stores a new one), so
handlers can encode them after unlocking. As in ORCID: POST returns 201 with no
body and a `Location` ending in a random put-code (pointing back at this
server; DSpace reads the put-code from it), PUT returns 200 with the work, and
DELETE returns 204. Every API write is credited to one client source,
`apiClientID`; PUT and DELETE of a work from any other source (such as the
seeded one) get 403. `validateWork` applies ORCID's checks, taken from
ORCID-Source's v3 `ActivityValidator` and `ExternalIDValidator`, the work
types in orcid-model's `WorkType.java`, the identifier types at
`https://pub.orcid.org/v3.0/identifiers`, and the limits in
`common-3.0.xsd`. Each refusal is an `apiError` with ORCID's status and error
code (9022 no title, 9023 external IDs, 9021 duplicate, 9010 not the source,
and so on). The single employment handlers still accept any ORCID and return
canned bodies, and nothing is stored for them. Tests that write works call
`resetWorks(t)` because the store is shared.

## Two model styles (there is a migration in progress)

- **`models/`**: structs that follow the real ORCID XSD, with element names
  qualified by namespace (`xml:"http://www.orcid.org/ns/person name"`), and
  `json` tags with ORCID's JSON keys. There are `Person`, `Record` (with
  preferences, history, and an `ActivitiesSummary` holding only `Works` and
  `Employments`; ORCID's other activity sections are optional and left out),
  `Work` (a full work, as posted and as read), and `Search`. Each is checked by round-trip tests: unmarshal a real ORCID
  sample from `models/testdata/`, marshal it back, and compare. XML uses
  `assertXMLEqual`, which ignores whitespace, attribute order, namespace
  prefixes and `xmlns` declarations, and can skip named elements (the record
  test skips the unmodeled activity sections). JSON uses `assertJSONEqual`
  against ORCID's JSON samples (`record-full.json`, `work-write*.json`); it ignores
  nulls, empty lists and objects, and ORCID's JSON-only `"transient": true`
  objects. Recent history prefers testing the marshaled output over comparing
  structs.
- **`main.go`**: the few simplified structs left: `GenericEmploymentResponse`
  (a single employment, built from `models` parts but covering only a few
  fields) and `OrcidError`.

To add a new schema-faithful model, follow the `Person` pattern: put the struct
in `models/`, add a real sample to `models/testdata/`, write a round-trip test,
then switch the handler over to the new struct.

**ORCID's XML and JSON differ in shape, field by field.** Check the JSON
sample, not the XML, for each field:

- `models.Value` is element text in XML but `{"value": ...}` in JSON (names,
  `url`, `country`, `journal-title`, a work contributor's `credit-name`).
  Other strings (`url-name`, `content`, `email`, `department-name`,
  `short-description`, `language-code`, `contributor-email`) are plain in both.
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
