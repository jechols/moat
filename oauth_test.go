package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// loginLinks fetches the login page for the given authorize query and returns
// its sign-in links, in order.
func loginLinks(t *testing.T, query url.Values) []*url.URL {
	t.Helper()
	req := httptest.NewRequest("GET", "/oauth/authorize?"+query.Encode(), nil)
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected the login page (200), got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("Expected HTML, got Content-Type %q", ct)
	}

	var links []*url.URL
	for _, m := range regexp.MustCompile(`<a href="([^"]*)"`).FindAllStringSubmatch(w.Body.String(), -1) {
		u, err := url.Parse(html.UnescapeString(m[1]))
		if err != nil {
			t.Fatalf("Unparseable link %q: %v", m[1], err)
		}
		links = append(links, u)
	}
	return links
}

func TestLoginPageOffersEachSeededPerson(t *testing.T) {
	links := loginLinks(t, url.Values{
		"client_id":     {"APP-TEST"},
		"response_type": {"code"},
		"scope":         {"/authenticate"},
		"redirect_uri":  {"https://app.example/cb?redirectUrl=https://app.example/home"},
		"state":         {"a b&c"},
	})

	if len(links) != len(seedPeople) {
		t.Fatalf("Expected %d links, got %d", len(seedPeople), len(links))
	}
	for i, p := range seedPeople {
		link := links[i]
		if link.Host != "app.example" || link.Path != "/cb" {
			t.Errorf("Link for %s goes to %s, want https://app.example/cb", p.orcid, link)
		}
		q := link.Query()
		if q.Get("code") != codePrefix+p.orcid {
			t.Errorf("Link for %s has code %q", p.orcid, q.Get("code"))
		}
		if q.Get("state") != "a b&c" || q.Get("redirectUrl") != "https://app.example/home" {
			t.Errorf("Link for %s lost state or the redirect URI's query: %s", p.orcid, link)
		}
	}
}

func TestLoginPageFocusesFirstPerson(t *testing.T) {
	req := httptest.NewRequest("GET", "/oauth/authorize?redirect_uri=https://app.example/cb", nil)
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	if got := strings.Count(w.Body.String(), "autofocus"); got != 1 {
		t.Errorf("Expected exactly one autofocus link, got %d", got)
	}
	if !regexp.MustCompile(`<a href="[^"]*" autofocus>Sofia Garcia`).MatchString(w.Body.String()) {
		t.Error("Expected the first link, Sofia Garcia, to have autofocus")
	}
}

func TestAutoLoginRedirectParams(t *testing.T) {
	t.Setenv(autoLoginEnv, "0000-0002-1001-2002")
	tests := []struct {
		name, redirectURI, state string
		want                     url.Values
	}{
		{
			name:        "DSpace-style redirect, no state",
			redirectURI: "https://dspace.example.edu/server/api/authn/orcid",
			want:        url.Values{"code": {"mock-auth-code-0000-0002-1001-2002"}},
		},
		{
			name:        "existing query string is kept",
			redirectURI: "https://app.example/cb?redirectUrl=https://app.example/home",
			state:       "xyz",
			want: url.Values{
				"redirectUrl": {"https://app.example/home"},
				"code":        {"mock-auth-code-0000-0002-1001-2002"},
				"state":       {"xyz"},
			},
		},
		{
			name:        "state with reserved characters round-trips",
			redirectURI: "https://app.example/cb",
			state:       "a b&c=d",
			want:        url.Values{"code": {"mock-auth-code-0000-0002-1001-2002"}, "state": {"a b&c=d"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := url.Values{"redirect_uri": {tt.redirectURI}}
			if tt.state != "" {
				q.Set("state", tt.state)
			}
			req := httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil)
			w := httptest.NewRecorder()
			setupRouter().ServeHTTP(w, req)

			if w.Code != http.StatusFound {
				t.Fatalf("Expected status Found, got %v", w.Code)
			}
			loc, err := url.Parse(w.Header().Get("Location"))
			if err != nil {
				t.Fatalf("Unparseable Location %q: %v", w.Header().Get("Location"), err)
			}
			base, _ := url.Parse(tt.redirectURI)
			if loc.Scheme != base.Scheme || loc.Host != base.Host || loc.Path != base.Path {
				t.Errorf("Expected redirect to %s, got %s", tt.redirectURI, loc)
			}
			if got := loc.Query(); got.Encode() != tt.want.Encode() {
				t.Errorf("Expected query %v, got %v", tt.want, got)
			}
		})
	}
}

func TestAutoLoginUnknownORCID(t *testing.T) {
	t.Setenv(autoLoginEnv, "9999-9999-9999-9999")
	req := httptest.NewRequest("GET", "/oauth/authorize?redirect_uri=https://app.example/cb", nil)
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Expected status 500 for an unseeded %s, got %v", autoLoginEnv, w.Code)
	}
}

func TestHandleAuthorizeBadRedirect(t *testing.T) {
	for _, redirectURI := range []string{"", "not-a-url", "javascript:alert(1)", "DATA:text/html,hi"} {
		req := httptest.NewRequest("GET", "/oauth/authorize?"+url.Values{"redirect_uri": {redirectURI}}.Encode(), nil)
		w := httptest.NewRecorder()
		setupRouter().ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("redirect_uri %q: expected status Bad Request, got %v", redirectURI, w.Code)
		}
	}
}

// postToken calls /oauth/token with form values and decodes the JSON reply.
func postToken(t *testing.T, form url.Values) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()
	setupRouter().ServeHTTP(w, req)

	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("Expected JSON from /oauth/token, got %q: %v", w.Body.String(), err)
	}
	return w.Code, body
}

func TestHandleToken(t *testing.T) {
	tests := []struct {
		name      string
		form      url.Values
		wantORCID string
		wantName  string
	}{
		{"code from the login page", url.Values{"grant_type": {"authorization_code"}, "code": {"mock-auth-code-0000-0003-3003-4004"}}, "0000-0003-3003-4004", "Wei Chen"},
		{"legacy fixed code", url.Values{"grant_type": {"authorization_code"}, "code": {"mock-auth-code-12345"}}, "0000-0001-2345-6789", "Sofia Garcia"},
		{"refresh token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"mock-refresh-token-0000-0006-9009-0000"}}, "0000-0006-9009-0000", "Elena Popov"},
		{"legacy refresh token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"mock-refresh-token-67890"}}, "0000-0001-2345-6789", "Sofia Garcia"},
		{"client credentials", url.Values{"grant_type": {"client_credentials"}, "client_id": {"APP-123"}}, "0000-0001-2345-6789", "Sofia Garcia"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := postToken(t, tt.form)
			if status != http.StatusOK {
				t.Fatalf("Expected status OK, got %d: %v", status, body)
			}
			if body["orcid"] != tt.wantORCID || body["name"] != tt.wantName {
				t.Errorf("Expected %s (%s), got %v", tt.wantName, tt.wantORCID, body)
			}
			if body["access_token"] == "" || body["refresh_token"] == "" {
				t.Errorf("Expected access and refresh tokens, got %v", body)
			}
		})
	}
}

func TestHandleTokenRejectsUnknownCredentials(t *testing.T) {
	for _, form := range []url.Values{
		{"grant_type": {"authorization_code"}, "code": {"made-up"}},
		{"grant_type": {"authorization_code"}, "code": {"mock-auth-code-9999-9999-9999-9999"}},
		{"grant_type": {"authorization_code"}},
		{"grant_type": {"refresh_token"}, "refresh_token": {"made-up"}},
	} {
		status, body := postToken(t, form)
		if status != http.StatusBadRequest || body["error"] != "invalid_grant" {
			t.Errorf("%v: expected 400 invalid_grant, got %d %v", form, status, body)
		}
	}
}

// TestLoginFlow follows a login-page link through the token endpoint to the
// person's record, as an app would.
func TestLoginFlow(t *testing.T) {
	links := loginLinks(t, url.Values{"redirect_uri": {"https://app.example/cb"}})
	john := links[1] // seedPeople[1] is John Smith

	status, token := postToken(t, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {john.Query().Get("code")},
		"client_id":     {"APP-TEST"},
		"client_secret": {"secret"},
	})
	if status != http.StatusOK || token["orcid"] != "0000-0002-1001-2002" {
		t.Fatalf("Expected John Smith's token, got %d %v", status, token)
	}

	person := getJSON(t, "/v3.0/"+token["orcid"].(string)+"/person")
	if got := jsonAt(person, "name", "given-names", "value"); got != "John" {
		t.Errorf("Expected John's person record, got given-names %v", got)
	}
}
