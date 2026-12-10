# MOAT: Mock orcid API Thing

Build a moat to test out authentication (and other tasks) without the pain of
the orcid.org sandbox!

**Note**: this is not well-tested and written almost entirely by Gemini. Don't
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
- `POST /oauth/token` returns a token for whoever the code is for. An unknown
  code gets ORCID's `invalid_grant` error. Other grant types (like
  `client_credentials`) get Sofia Garcia's token.
- `GET /v3.0/{orcid}/record`, `/person`, `/works` and `/employments` work for
  the seeded people; other ORCID iDs get a 404.
- `work` and `employment` accept GET, POST, PUT and DELETE for any ORCID iD and
  answer the way ORCID does, but nothing is saved.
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
`orcid.token-url` and `orcid.api-url` to one the backend can reach.

The first time someone signs in, DSpace registers them (if self-registration
is on) with their mock email, such as `sofia.garcia@mock.edu`. After that it
finds them by ORCID iD. To test a first-time login again, pick someone who
hasn't signed in yet.
