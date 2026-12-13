package connections_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
)

const services = "http://localhost:5173/services"

// connectable serves a database with github connectable, at a provider whose
// token endpoint answers status and body.
func connectable(t *testing.T, status int, body string) *apitest.WorkflowsServer {
	t.Helper()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(provider.Close)
	return apitest.ServeWorkflows(t, server.Server{ReturnURL: services, OAuth2: map[string]*oauth2.Config{"github": {
		ClientID: "id", ClientSecret: "client-secret", RedirectURL: "http://localhost:8080/api/connections/github/callback", Scopes: []string{"read"},
		Endpoint: oauth2.Endpoint{AuthURL: "https://provider.example/authorize", TokenURL: provider.URL, AuthStyle: oauth2.AuthStyleInParams},
	}}})
}

const granted = `{"access_token":"access-secret","refresh_token":"refresh-secret","expires_in":3600}`

// start starts connecting the user of h to github and returns the state the
// provider will send back.
func start(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := apitest.Send(t, h, http.MethodPost, path, `{"service":"github"}`, nil)
	var body struct{ AuthorizationURL string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusAccepted {
		t.Fatalf("POST: status = %d; body %s", rec.Code, rec.Body)
	}
	u, err := url.Parse(body.AuthorizationURL)
	if err != nil || u.Host != "provider.example" || u.Query().Get("state") == "" {
		t.Fatalf("authorizationUrl = %q, want the provider with a state", body.AuthorizationURL)
	}
	return u.Query().Get("state")
}

// callback sends h the query the provider sends the browser back with, and
// returns the address the browser is then sent to.
func callback(t *testing.T, h http.Handler, query url.Values) string {
	t.Helper()
	rec := apitest.Send(t, h, http.MethodGet, path+"/github/callback?"+query.Encode(), "", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("callback: status = %d; body %s", rec.Code, rec.Body)
	}
	return rec.Header().Get("Location")
}

func TestAUserConnectsAService(t *testing.T) {
	t.Parallel()
	bob := connectable(t, 200, granted).As("bob")
	state := start(t, bob)
	if got := list(t, bob); len(got) != 0 {
		t.Errorf("before the consent bob lists %+v, want nothing", got)
	}
	if got, want := callback(t, bob, url.Values{"state": {state}, "code": {"the-code"}}), services+"?service=github"; got != want {
		t.Errorf("bob is sent to %s, want %s", got, want)
	}
	if got := list(t, bob); len(got) != 1 || got[0].Service != "github" || got[0].Status != "connected" {
		t.Errorf("bob lists %+v, want github connected", got)
	}
	want := services + "?error=connection.state_invalid&service=github"
	if got := callback(t, bob, url.Values{"state": {state}, "code": {"the-code"}}); got != want {
		t.Errorf("the callback sent again sends bob to %s, want %s", got, want)
	}
}

func TestACallbackThatFailsTellsTheServicesScreenWhy(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, answer string
		status       int
		query        url.Values // the state is added unless it has one
		want         string
	}{
		{"refused consent", granted, 200, url.Values{"error": {"access_denied"}}, "connection.consent_refused"},
		{"wrong state", granted, 200, url.Values{"state": {"wrong"}, "code": {"the-code"}}, "connection.state_invalid"},
		{"refused consent with a wrong state", granted, 200, url.Values{"state": {"wrong"}, "error": {"access_denied"}}, "connection.state_invalid"},
		{"another error of the provider", granted, 200, url.Values{"error": {"server_error"}}, "connection.failed"},
		{"no code", granted, 200, url.Values{}, "connection.failed"},
		{"NUL in the code", `{"error":"invalid_grant"}`, 400, url.Values{"code": {"\x00"}}, "connection.failed"},
		{"NUL in the state", granted, 200, url.Values{"state": {"\x00"}, "code": {"the-code"}}, "connection.state_invalid"},
		{"a scope refused", `{"access_token":"access-secret","scope":"other"}`, 200, url.Values{"code": {"the-code"}}, "connection.scopes_missing"},
		{"provider down", `down`, 503, url.Values{"code": {"the-code"}}, "connection.failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bob := connectable(t, tt.status, tt.answer).As("bob")
			state := start(t, bob)
			if !tt.query.Has("state") {
				tt.query.Set("state", state)
			}
			if got, want := callback(t, bob, tt.query), services+"?error="+tt.want+"&service=github"; got != want {
				t.Errorf("bob is sent to %s, want %s", got, want)
			}
			if got := list(t, bob); len(got) != 0 {
				t.Errorf("bob lists %+v, want nothing", got)
			}
		})
	}
}

// eve sends bob the address of the provider she was given. If his consent
// connected his account to hers, she would act on it.
func TestAUserCannotGetTheAccountOfAnotherOne(t *testing.T) {
	t.Parallel()
	s := connectable(t, 200, granted)
	bob, eve := s.As("bob"), s.As("eve")
	query := url.Values{"state": {start(t, eve)}, "code": {"the-code-of-bob"}}
	noSession := apitest.WithSessionCookie(s.Handler(), "no such session")
	for name, h := range map[string]http.Handler{"bob": bob, "a browser without a session": s.Handler(), "one whose session ended": noSession} {
		if got, want := callback(t, h, query), services+"?error=connection.state_invalid&service=github"; got != want {
			t.Errorf("%s is sent to %s, want %s", name, got, want)
		}
	}
	if got := append(list(t, bob), list(t, eve)...); len(got) != 0 {
		t.Errorf("connected %+v, want nothing", got)
	}
}

// The redirects are fixed by the configuration: nothing a request holds
// changes them.
func TestNoRequestChoosesWhereABrowserIsSent(t *testing.T) {
	t.Parallel()
	bob := connectable(t, 200, granted).As("bob")
	for _, header := range []string{"Host", "X-Forwarded-Host", "Origin", "Referer"} {
		req := httptest.NewRequest(http.MethodGet, path+"/github/callback?state=x&redirect_uri=https://evil.example&next=//evil.example", nil)
		req.Header.Set(header, "evil.example")
		req.Host = "evil.example"
		rec := httptest.NewRecorder()
		bob.ServeHTTP(rec, req)
		if got := rec.Header().Get("Location"); !strings.HasPrefix(got, services+"?") || strings.Contains(got, "evil") {
			t.Errorf("with %s, the browser is sent to %q", header, got)
		}
	}
}

func TestAServiceThatCannotBeConnected(t *testing.T) {
	t.Parallel()
	bob := connectable(t, 200, granted).As("bob")
	for _, service := range []string{"gmail", "nope", "", "GitHub", "\\u0000"} {
		rec := apitest.Send(t, bob, http.MethodPost, path, `{"service":"`+service+`"}`, nil)
		if p := apitest.DecodeProblem(t, rec, http.StatusUnprocessableEntity); p.Code != "connection.service_unknown" {
			t.Errorf("%q: code = %s, want connection.service_unknown", service, p.Code)
		}
	}
	rec := apitest.Send(t, bob, http.MethodGet, path+"/gmail/callback?state=x&code=x", "", nil)
	if p := apitest.DecodeProblem(t, rec, http.StatusNotFound); p.Code != "connection.service_unknown" {
		t.Errorf("callback: code = %s, want connection.service_unknown", p.Code)
	}
}

func TestADatabaseThatFailsConnectsNothing(t *testing.T) {
	t.Parallel()
	s := connectable(t, 200, granted)
	bob := s.As("bob")
	state := start(t, bob)
	s.Exec("DROP TABLE authorizations")
	rec := apitest.Send(t, bob, http.MethodPost, path, `{"service":"github"}`, nil)
	if p := apitest.DecodeProblem(t, rec, http.StatusInternalServerError); p.Code != "server.internal" {
		t.Errorf("POST: code = %s, want server.internal", p.Code)
	}
	want := services + "?error=connection.failed&service=github"
	if got := callback(t, bob, url.Values{"state": {state}, "code": {"the-code"}}); got != want {
		t.Errorf("bob is sent to %s, want %s", got, want)
	}
}
