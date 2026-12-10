package main

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Authorization codes and tokens name the ORCID iD they were issued for, so
// /oauth/token can tell who signed in on the login page.
const (
	codePrefix         = "mock-auth-code-"
	accessTokenPrefix  = "mock-access-token-"
	refreshTokenPrefix = "mock-refresh-token-"

	// Before codes named a person, MOAT always issued these, for Sofia
	// Garcia. They still mean her.
	legacyCode         = "mock-auth-code-12345"
	legacyRefreshToken = "mock-refresh-token-67890"
	defaultORCID       = "0000-0001-2345-6789"
)

// autoLoginEnv names the environment variable that skips the login page: set
// it to a seeded ORCID iD and /oauth/authorize redirects at once as that
// person, as MOAT always did before it had a login page.
const autoLoginEnv = "MOAT_AUTO_LOGIN"

// TokenResponse represents the OAuth 2.0 response. DSpace parses it with
// Jackson's defaults, which reject unknown fields, so don't add any.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	Name         string `json:"name"`
	ORCID        string `json:"orcid"`
}

// seedPerson finds a demo person by ORCID iD.
func seedPerson(orcid string) (person seed, ok bool) {
	for _, p := range seedPeople {
		if p.orcid == orcid {
			return p, true
		}
	}
	return seed{}, false
}

// orcidFromCredential returns the seeded ORCID iD that a code or refresh
// token names.
func orcidFromCredential(value, prefix, legacy string) (string, bool) {
	if value == legacy {
		return defaultORCID, true
	}
	orcid, found := strings.CutPrefix(value, prefix)
	if !found {
		return "", false
	}
	_, ok := seedPerson(orcid)
	return orcid, ok
}

func tokenFor(orcid string) TokenResponse {
	p, _ := seedPerson(orcid)
	return TokenResponse{
		AccessToken:  accessTokenPrefix + orcid,
		TokenType:    "bearer",
		RefreshToken: refreshTokenPrefix + orcid,
		ExpiresIn:    631138518, // ~20 years, as ORCID issues
		Scope:        "/read-limited /activities/update",
		Name:         p.given + " " + p.family,
		ORCID:        orcid,
	}
}

func handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, "invalid_request", "Unreadable form body")
		return
	}

	orcid := defaultORCID
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		code := r.Form.Get("code")
		var ok bool
		if orcid, ok = orcidFromCredential(code, codePrefix, legacyCode); !ok {
			writeOAuthError(w, "invalid_grant", "Invalid authorization code: "+code)
			return
		}
	case "refresh_token":
		token := r.Form.Get("refresh_token")
		var ok bool
		if orcid, ok = orcidFromCredential(token, refreshTokenPrefix, legacyRefreshToken); !ok {
			writeOAuthError(w, "invalid_grant", "Invalid refresh token: "+token)
			return
		}
	}
	// Other grants (client_credentials, or none) get Sofia's token, as before.

	// Token endpoint always returns JSON
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(tokenFor(orcid))
}

// writeOAuthError sends an OAuth 2.0 error (RFC 6749 section 5.2), as
// ORCID's token endpoint does.
func writeOAuthError(w http.ResponseWriter, code, description string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": description})
}

// parseRedirectURI checks that redirect_uri is an absolute URL that is safe
// to put in a link.
func parseRedirectURI(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, errors.New("missing redirect_uri")
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return nil, errors.New("invalid redirect_uri: it must be an absolute URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "javascript", "data", "vbscript":
		return nil, errors.New("invalid redirect_uri: scheme not allowed")
	}
	return u, nil
}

// authRedirect is where to send the browser after orcid signs in: the
// redirect URI with code (and state) added. The redirect URI may already have
// a query string, which must be kept (RFC 6749 section 3.1.2), so the new
// parameters are appended to it.
func authRedirect(redirectURI *url.URL, orcid, state string) string {
	target := *redirectURI
	params := url.Values{"code": {codePrefix + orcid}}
	if state != "" {
		params.Set("state", state)
	}
	if target.RawQuery != "" {
		target.RawQuery += "&"
	}
	target.RawQuery += params.Encode()
	return target.String()
}

func handleAuthorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	redirectURI, err := parseRedirectURI(query.Get("redirect_uri"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	state := query.Get("state")

	if orcid := os.Getenv(autoLoginEnv); orcid != "" {
		if _, ok := seedPerson(orcid); !ok {
			http.Error(w, autoLoginEnv+" is not a seeded ORCID iD: "+orcid, http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, authRedirect(redirectURI, orcid, state), http.StatusFound)
		return
	}

	page := loginPage{
		RedirectURI: query.Get("redirect_uri"),
		ClientID:    query.Get("client_id"),
		Scope:       query.Get("scope"),
	}
	for _, p := range seedPeople {
		page.People = append(page.People, loginChoice{
			Name:  p.given + " " + p.family,
			ORCID: p.orcid,
			// parseRedirectURI has ruled out script schemes, so the link is
			// safe to use even when html/template wouldn't know its scheme.
			URL: template.URL(authRedirect(redirectURI, p.orcid, state)),
		})
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := loginTemplate.Execute(w, page); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

type loginPage struct {
	RedirectURI, ClientID, Scope string
	People                       []loginChoice
}

type loginChoice struct {
	Name, ORCID string
	URL         template.URL
}

// loginTemplate is the login page: one link per seeded person. The first link
// has focus, so Enter signs in as Sofia Garcia, and Tab moves between people.
var loginTemplate = template.Must(template.New("login").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Sign in to MOAT</title>
<style>
  body { font-family: system-ui, sans-serif; max-width: 36rem; margin: 2rem auto; padding: 0 1rem; line-height: 1.5; }
  ul { list-style: none; padding: 0; }
  li { margin: 0.5rem 0; }
  a { display: block; padding: 0.75rem 1rem; border: 1px solid #767676; border-radius: 6px; color: inherit; text-decoration: none; }
  a:hover, a:focus { background: #eef3ff; outline: 3px solid #1a56c4; outline-offset: 2px; }
  .orcid { font-family: ui-monospace, monospace; }
</style>
</head>
<body>
<main>
<h1>Sign in to MOAT</h1>
<p>MOAT is a mock ORCID server. Choose who to sign in as. You'll go back to
<code>{{.RedirectURI}}</code>{{if .ClientID}} for client <code>{{.ClientID}}</code>{{end}}.</p>
{{if .Scope}}<p>Requested scope: <code>{{.Scope}}</code></p>{{end}}
<ul>
{{range $i, $p := .People}}  <li><a href="{{$p.URL}}"{{if eq $i 0}} autofocus{{end}}>{{$p.Name}} <span class="orcid">({{$p.ORCID}})</span></a></li>
{{end}}</ul>
</main>
</body>
</html>
`))
