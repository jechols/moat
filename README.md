# MOAT: Mock orcid API Thing

Build a moat to test out authentication (and other tasks) without the pain of
the orcid.org sandbox!

**Note**: this is not well-tested and written almost entirely by AI. Don't
expect the code to look good. Don't use it as an example of best practices.
Don't expect the app to do what it claims. This is just a test to see if we can
do local dev against an easy-to-use *local* API.

## Running it

```bash
make            # builds bin/moat
./bin/moat      # listens on :8080; set MOAT_PORT (or PORT) to change it
make test

# Skip the login page and always sign in as one seeded person:
MOAT_AUTO_LOGIN=0000-0001-2345-6789 ./bin/moat
```

What it does:

- `GET /oauth/authorize` shows a login page listing the six seeded people (see
  `seedPeople` in `main.go`). There are no passwords: pick someone and you're
  sent back to `redirect_uri` with a code for that person (and your `state`).
  The first person, Sofia Garcia, has focus, so Enter picks her. With
  `MOAT_AUTO_LOGIN` set, there is no page: you go straight back as that person.
- `POST /oauth/token` returns a token for whoever the code is for, granting
  the `scope` asked for at `/oauth/authorize` (refreshed tokens keep it). An
  unknown code gets ORCID's `invalid_grant` error. Other grant types (like
  `client_credentials`) get Sofia Garcia's token, with the scope they ask for.
- `POST /oauth/revoke` answers 200 for any token. Tokens aren't checked
  anywhere, so there's nothing to revoke.
- `GET /v3.0/{orcid}/record`, `/person`, `/works` and `/employments` work for
  the seeded people; other ORCID iDs get a 404.
- `POST /v3.0/{orcid}/work` adds a work (XML or JSON) to a seeded person's
  record, so it shows up in `/works`, `/record` and `/work/{putCode}`. MOAT
  checks each work the way ORCID does, and refuses a bad one with ORCID's
  status and error code: no title, an unknown work type, no external
  identifier with relationship `self`, a duplicate of one you already added,
  an abstract over 5000 characters, and so on. `PUT` and `DELETE` work on
  works added through the API. Each person also starts with one work they
  "added themselves" on ORCID, which you can read but not change (403, as in
  ORCID). Works are kept in memory, so restarting MOAT clears them.
- `employment` accepts GET, POST, PUT and DELETE for any ORCID iD and answers
  the way ORCID does, but nothing is saved.
- `GET /v3.0/search` returns one fixed result (or a 500 if `q` contains
  "error").

`/v3.0/` responses are XML unless the `Accept` header asks for JSON
(`application/json` or `application/vnd.orcid+json`). Both follow ORCID's
shapes, which differ (JSON wraps many strings as `{"value": ...}` and gives
dates as epoch milliseconds, for example).

## Using it with DSpace

With ORCID login already enabled in DSpace, point its ORCID settings (from
`config/modules/orcid.cfg`) at MOAT in `local.cfg`:

```
orcid.domain-url = http://moat.example:8080
orcid.api-url = http://moat.example:8080/v3.0
orcid.public-url = http://moat.example:8080/v3.0
orcid.application-client-id = APP-ANYTHING
orcid.application-client-secret = anything
```

`orcid.authorize-url` and `orcid.token-url` default to paths under
`orcid.domain-url`. The client ID and secret can be anything, but they can't be
blank, or DSpace won't build the login URL.

The authorize URL is opened by the **browser**, but the token and API URLs are
called by the **DSpace backend**. If those see MOAT under different hostnames
(for example, a Docker service name that only resolves inside the Docker
network), set `orcid.authorize-url` to an address the browser can reach, and
`orcid.token-url`, `orcid.revoke-url`, `orcid.api-url` and `orcid.public-url`
to one the backend can reach.

The first time someone signs in, DSpace registers them (if self-registration
is on) with their mock email, such as `sofia.garcia@mock.edu`. After that it
finds them by ORCID iD. To test a first-time login again, pick someone who
hasn't signed in yet.

### Pushing works (such as theses) to ORCID

These notes come from DSpace 9.4's code. DSpace's ORCID synchronization is
off by default; turn it on with `orcid.synchronization-enabled = true`.
Connecting a researcher profile to ORCID uses the same login page. DSpace
stores the scope MOAT grants, which is whatever it asked for, so the profile's
ORCID tab won't warn about missing scopes. Disconnecting calls
`orcid.revoke-url` (by default `/oauth/revoke` under `orcid.domain-url`).
Once connected, DSpace pushes publications as ORCID works:

- Each work is identified by the item's handle (an external ID of type
  `handle`, relationship `self`), and the handle URL becomes the work's `url`.
- The work type comes from `dc.type`, mapped by
  `config/crosswalks/orcid/mapConverter-dspace-to-orcid-publication-type.properties`.
  `Thesis` maps to `dissertation-thesis`. A `dc.type` that isn't in that file
  becomes `undefined`, which ORCID accepts, so check the type of what arrives.
- DSpace checks each work itself before sending it: it needs a title, a type
  and at least one external ID (the handle counts), and a publication year,
  if given, from 1900 on. A work that fails never reaches MOAT, and DSpace
  doesn't record it in its ORCID queue history.
- To see what arrived, open `/v3.0/{orcid}/works` or `/v3.0/{orcid}/work/{putCode}`
  in a browser. MOAT's log shows each request's body, so you can see exactly
  what DSpace sent. If MOAT refuses a work, DSpace records ORCID's error
  message in its ORCID queue history.
- DSpace can also push profile details (`/address`, `/other-names`,
  `/researcher-urls`, `/external-identifiers`, `/keywords`) and projects
  (`/funding`). MOAT doesn't mock those, so they fail with a 404.
- After a restart, MOAT has forgotten the works. DSpace still has their
  put-codes, so its updates get a 404, recorded as an error. Its deletes
  count a 404 as already deleted.
