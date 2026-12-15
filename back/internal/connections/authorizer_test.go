package connections_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

const redirectURL = "http://localhost:8080/api/connections/github/callback"

// authorizer connects users to github, which asks for the scopes read and
// write, and has gmail without a redirect URL.
func (p *provider) authorizer(t *testing.T, db *gorm.DB) *connections.Authorizer {
	t.Helper()
	return p.authorizerCalling(t, db, httpclient.New(httpclient.Defaults))
}

// authorizerCalling is authorizer with the shared client client.
func (p *provider) authorizerCalling(t *testing.T, db *gorm.DB, client *http.Client) *connections.Authorizer {
	t.Helper()
	github := &oauth2.Config{
		ClientID: "id", ClientSecret: "client-secret", RedirectURL: redirectURL, Scopes: []string{"read", "write"},
		Endpoint: oauth2.Endpoint{AuthURL: "https://provider.example/authorize?prompt=consent", TokenURL: p.url, AuthStyle: oauth2.AuthStyleInParams},
	}
	return connections.NewAuthorizer(dbtest.Connections(t, db), map[string]*oauth2.Config{"github": github, "gmail": {ClientID: "id"}}, client)
}

// start starts a connection of user to github, and returns the query of the
// address they are sent to.
func start(t *testing.T, a *connections.Authorizer, user uuid.UUID) url.Values {
	t.Helper()
	address, err := a.Start(t.Context(), user, "github")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != "https://provider.example/authorize" {
		t.Fatalf("Start() = %s, %v; want the page of the provider", address, err)
	}
	return u.Query()
}

func finish(t *testing.T, a *connections.Authorizer, user uuid.UUID, state string) error {
	t.Helper()
	_, err := a.Finish(t.Context(), user, "github", connections.Callback{State: state, Code: "the-code"})
	return err
}

// exchanged is an answer of the provider that grants both scopes.
const exchanged = `{"access_token":"access-new","refresh_token":"refresh-new","expires_in":3600,"scope":"write,read"}`

func TestAUserConnectsAService(t *testing.T) {
	t.Parallel()
	_, db, bob, eve := newStore(t)
	var sent atomic.Value
	p := newProvider(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		sent.Store(r.PostForm)
		answers(200, exchanged)(w, r)
	})
	a := p.authorizer(t, db)

	asked := start(t, a, bob)
	for name, want := range map[string]string{
		"response_type": "code", "client_id": "id", "redirect_uri": redirectURL, "scope": "read write",
		"prompt": "consent", "code_challenge_method": "S256",
	} {
		if got := asked.Get(name); got != want {
			t.Errorf("the provider is asked %s=%q, want %q", name, got, want)
		}
	}
	if err := finish(t, a, bob, asked.Get("state")); err != nil {
		t.Fatal(err)
	}

	form := sent.Load().(url.Values)
	for name, want := range map[string]string{
		"grant_type": "authorization_code", "code": "the-code", "redirect_uri": redirectURL, "client_secret": "client-secret",
	} {
		if got := form.Get(name); got != want {
			t.Errorf("the exchange sends %s=%q, want %q", name, got, want)
		}
	}
	// What the provider computes to check that the same client asked (RFC 7636, 4.6).
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	if got := base64.RawURLEncoding.EncodeToString(sum[:]); got != asked.Get("code_challenge") {
		t.Errorf("the verifier gives the challenge %q, the provider was sent %q", got, asked.Get("code_challenge"))
	}

	c := stored(t, db, bob)
	if c.AccessToken != "access-new" || text(c.RefreshToken) != "refresh-new" || c.Scopes != "write,read" ||
		c.ExpiresAt == nil || time.Until(*c.ExpiresAt) < 50*time.Minute || time.Until(*c.ExpiresAt) > time.Hour {
		t.Errorf("stored %+v, want what the provider answered, for an hour", c)
	}
	if got := services(t, dbtest.Connections(t, db), eve); len(got) != 0 {
		t.Errorf("eve is connected to %v, want nothing", got)
	}
}

func TestAProviderThatGivesOnlyAnAccessToken(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	a := newProvider(t, answers(200, `{"access_token":"access-new","scope":""}`)).authorizer(t, db)
	if err := finish(t, a, bob, start(t, a, bob).Get("state")); err != nil {
		t.Fatal(err)
	}
	if c := stored(t, db, bob); c.RefreshToken != nil || c.ExpiresAt != nil || c.Scopes != "read write" {
		t.Errorf("stored %+v, want no refresh token, no expiry and the scopes asked for", c)
	}
}

func TestConnectingAgainReplacesTheTokens(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
	if err := db.Exec("UPDATE connections SET broken_reason = 'connection.expired'").Error; err != nil {
		t.Fatal(err)
	}
	a := newProvider(t, answers(200, exchanged)).authorizer(t, db)
	if err := finish(t, a, bob, start(t, a, bob).Get("state")); err != nil {
		t.Fatal(err)
	}
	if c := stored(t, db, bob); c.AccessToken != "access-new" || text(c.RefreshToken) != "refresh-new" || c.BrokenReason != nil {
		t.Errorf("stored %+v, want the new tokens, not broken", c)
	}
}

func TestAStateWorksOnceForItsUserAndService(t *testing.T) {
	t.Parallel()
	for name, try := range map[string]func(t *testing.T, a *connections.Authorizer, db *gorm.DB, bob, eve uuid.UUID, state string) error{
		"unknown": func(t *testing.T, a *connections.Authorizer, _ *gorm.DB, bob, _ uuid.UUID, _ string) error {
			return finish(t, a, bob, "unknown")
		},
		"empty": func(t *testing.T, a *connections.Authorizer, _ *gorm.DB, bob, _ uuid.UUID, _ string) error {
			return finish(t, a, bob, "")
		},
		// eve follows the address bob was given: bob must not get her account.
		"another user": func(t *testing.T, a *connections.Authorizer, _ *gorm.DB, _, eve uuid.UUID, state string) error {
			return finish(t, a, eve, state)
		},
		"no user": func(t *testing.T, a *connections.Authorizer, _ *gorm.DB, _, _ uuid.UUID, state string) error {
			return finish(t, a, uuid.Nil, state)
		},
		"another service": func(t *testing.T, a *connections.Authorizer, db *gorm.DB, bob, _ uuid.UUID, state string) error {
			if err := db.Exec("UPDATE authorizations SET service = 'gmail'").Error; err != nil {
				t.Fatal(err)
			}
			return finish(t, a, bob, state)
		},
		"expired": func(t *testing.T, a *connections.Authorizer, db *gorm.DB, bob, _ uuid.UUID, state string) error {
			if err := db.Exec("UPDATE authorizations SET expires_at = expires_at - interval '10 minutes 1 second'").Error; err != nil {
				t.Fatal(err)
			}
			return finish(t, a, bob, state)
		},
		"replaced by a newer one": func(t *testing.T, a *connections.Authorizer, _ *gorm.DB, bob, _ uuid.UUID, state string) error {
			start(t, a, bob)
			return finish(t, a, bob, state)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store, db, bob, eve := newStore(t)
			p := newProvider(t, answers(200, exchanged))
			a := p.authorizer(t, db)
			state := start(t, a, bob).Get("state")
			if err := try(t, a, db, bob, eve, state); !errors.Is(err, connections.ErrStateInvalid) {
				t.Errorf("Finish() = %v, want ErrStateInvalid", err)
			}
			if got := append(services(t, store, bob), services(t, store, eve)...); len(got) != 0 || p.calls.Load() != 0 {
				t.Errorf("connected %v after %d calls to the provider, want nothing, none", got, p.calls.Load())
			}
		})
	}
}

// A browser that sends the callback twice at once uses its state once.
func TestSimultaneousCallbacksExchangeOneCode(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	p := newProvider(t, answers(200, exchanged))
	a := p.authorizer(t, db)
	state := start(t, a, bob).Get("state")
	var refused atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := finish(t, a, bob, state); errors.Is(err, connections.ErrStateInvalid) {
				refused.Add(1)
			} else if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if refused.Load() != 7 || p.calls.Load() != 1 {
		t.Errorf("%d callbacks refused and %d codes exchanged, want 7 and 1", refused.Load(), p.calls.Load())
	}
}

func TestAStateStillWorksJustBeforeItExpires(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	a := newProvider(t, answers(200, exchanged)).authorizer(t, db)
	state := start(t, a, bob).Get("state")
	if err := db.Exec("UPDATE authorizations SET expires_at = expires_at - interval '9 minutes 30 seconds'").Error; err != nil {
		t.Fatal(err)
	}
	if err := finish(t, a, bob, state); err != nil {
		t.Errorf("Finish() after 9 min 30 s = %v, want a connection", err)
	}
}

// A user without any click leaves one row, however many times they start.
func TestAUserHasOneAuthorizationPerServiceWithItsStateHashed(t *testing.T) {
	t.Parallel()
	_, db, bob, eve := newStore(t)
	a := newProvider(t, answers(200, exchanged)).authorizer(t, db)
	states := map[string]bool{}
	for range 5 {
		states[start(t, a, bob).Get("state")] = true
	}
	start(t, a, eve)
	var rows []string
	if err := db.Raw("SELECT authorizations::text FROM authorizations").Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(states) != 5 {
		t.Errorf("%d rows and %d states, want 2 and 5", len(rows), len(states))
	}
	for state := range states {
		if len(state) < 26 || strings.Contains(strings.Join(rows, " "), state) {
			t.Errorf("the state %q is short, or in clear in %q", state, rows)
		}
	}
}

func TestACallbackThatCannotConnectKeepsWhatTheUserHad(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		got    connections.Callback
		answer http.HandlerFunc
		want   error // nil for another error
		calls  int32
	}{
		{"consent refused", connections.Callback{Error: "access_denied"}, answers(200, exchanged), connections.ErrConsentRefused, 0},
		{"consent refused, with a code", connections.Callback{Error: "access_denied", Code: "the-code"}, answers(200, exchanged), connections.ErrConsentRefused, 0},
		{"another error", connections.Callback{Error: "temporarily_unavailable"}, answers(200, exchanged), nil, 0},
		{"no code", connections.Callback{}, answers(200, exchanged), nil, 0},
		{"one scope refused", connections.Callback{Code: "the-code"}, answers(200, `{"access_token":"secret-new","scope":"read"}`), connections.ErrScopesMissing, 1},
		{"code refused", connections.Callback{Code: "the-code"}, answers(400, `{"error":"invalid_grant","error_description":"secret-new"}`), nil, 1},
		{"code refused by GitHub, with 200", connections.Callback{Code: "the-code"}, answers(200, `{"error":"bad_verification_code"}`), nil, 1},
		{"unavailable", connections.Callback{Code: "the-code"}, answers(503, `secret-new`), nil, 1},
		{"not JSON", connections.Callback{Code: "the-code"}, answers(200, `secret-new`), nil, 1},
		{"no token", connections.Callback{Code: "the-code"}, answers(200, `{}`), nil, 1},
		{"redirected elsewhere", connections.Callback{Code: "the-code"}, http.RedirectHandler("/elsewhere", http.StatusTemporaryRedirect).ServeHTTP, nil, 1},
		{"hangs", connections.Callback{Code: "the-code"}, func(_ http.ResponseWriter, r *http.Request) { _ = r.ParseForm(); <-r.Context().Done() }, nil, 1},
		{"body never ends", connections.Callback{Code: "the-code"}, endlessBody, nil, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, db, bob, _ := newStore(t)
			connectExpiring(t, db, bob, time.Hour, "refresh-old", "")
			p := newProvider(t, tt.answer)
			a := p.authorizerCalling(t, db, httpclient.New(httpclient.Limits{Connect: time.Second, Request: 300 * time.Millisecond}))
			tt.got.State = start(t, a, bob).Get("state")
			begin := time.Now()
			_, err := a.Finish(t.Context(), bob, "github", tt.got)
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("Finish() = %v, want an error, %v", err, tt.want)
			}
			if tt.want == nil && (errors.Is(err, connections.ErrStateInvalid) || errors.Is(err, connections.ErrConsentRefused) || errors.Is(err, connections.ErrScopesMissing)) {
				t.Errorf("Finish() = %v, want a fault of the provider", err)
			}
			if took := time.Since(begin); took > 5*time.Second {
				t.Errorf("gave up after %s, want the limit of 300 ms", took)
			}
			if limited := tt.name == "hangs" || tt.name == "body never ends"; limited != strings.Contains(err.Error(), "no complete answer within 300ms (HTTP_REQUEST_TIMEOUT)") {
				t.Errorf("error %q: naming the request limit is %v, want %v", err, !limited, limited)
			}
			for _, secret := range []string{"secret-new", "client-secret", "the-code"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the error holds a secret: %v", err)
				}
			}
			if p.calls.Load() != tt.calls {
				t.Errorf("asked the provider %d times, want %d", p.calls.Load(), tt.calls)
			}
			if c := stored(t, db, bob); c.AccessToken != "access-old" {
				t.Errorf("stored %+v, want the connection bob had", c)
			}
			if err := finish(t, a, bob, tt.got.State); !errors.Is(err, connections.ErrStateInvalid) {
				t.Errorf("the state used again: %v, want ErrStateInvalid", err)
			}
		})
	}
}

// The error of a callback is written by whoever calls it.
func TestTheErrorOfACallbackIsCut(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	a := newProvider(t, answers(200, exchanged)).authorizer(t, db)
	_, err := a.Finish(t.Context(), bob, "github", connections.Callback{State: start(t, a, bob).Get("state"), Error: strings.Repeat("\n", 10000)})
	if err == nil || len(err.Error()) > 300 || strings.Contains(err.Error(), "\n") {
		t.Errorf("error of %d bytes, want one quoted line of 300 at most", len(err.Error()))
	}
}

func TestAServiceWithoutARedirectURLCannotBeConnected(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	a := newProvider(t, answers(200, exchanged)).authorizer(t, db)
	if !a.Connectable("github") {
		t.Error("github is not connectable, want it to be")
	}
	for _, service := range []string{"gmail", "nope", ""} {
		_, startErr := a.Start(t.Context(), bob, service)
		_, finishErr := a.Finish(t.Context(), bob, service, connections.Callback{State: "x", Code: "x"})
		if a.Connectable(service) || !errors.Is(startErr, connections.ErrNotConnectable) || !errors.Is(finishErr, connections.ErrNotConnectable) {
			t.Errorf("%q: Start() = %v, Finish() = %v, want ErrNotConnectable", service, startErr, finishErr)
		}
	}
}

// The code and the state are spent: the user would have to consent again.
func TestAConnectionIsSavedEvenWhenTheBrowserLeaves(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	ctx, leave := context.WithCancel(t.Context())
	p := newProvider(t, func(w http.ResponseWriter, r *http.Request) {
		leave()
		answers(200, exchanged)(w, r)
	})
	a := p.authorizer(t, db)
	if _, err := a.Finish(ctx, bob, "github", connections.Callback{State: start(t, a, bob).Get("state"), Code: "the-code"}); err != nil {
		t.Fatal(err)
	}
	if c := stored(t, db, bob); c.AccessToken != "access-new" {
		t.Errorf("stored %+v, want the new tokens", c)
	}
}

func TestCheckAddressesRefusesWhereABrowserCannotBeSent(t *testing.T) {
	t.Parallel()
	const services = "http://localhost:5173/services"
	for _, tt := range []struct {
		redirect, back string
		want           string // named by the error, empty for none
	}{
		{redirectURL, services, ""},
		{"https://area.example/api/connections/github/callback", "https://area.example/services", ""},
		{"", "", ""}, // nothing can be connected
		{"", "nonsense", ""},
		{redirectURL, "", "CONNECTIONS_RETURN_URL"},
		{redirectURL, "/services", "CONNECTIONS_RETURN_URL"},
		{redirectURL, "javascript:alert(1)", "CONNECTIONS_RETURN_URL"},
		{redirectURL, "//evil.example", "CONNECTIONS_RETURN_URL"},
		{redirectURL, services + "?x=1", "CONNECTIONS_RETURN_URL"},
		{redirectURL, "http://:0", "CONNECTIONS_RETURN_URL"},
		{redirectURL, "http://%zz", "CONNECTIONS_RETURN_URL"},
		{redirectURL + "#x", services, "github"},
		{"https://area.example@evil.example/", services, "github"},
		{"localhost:8080", services, "github"},
	} {
		err := connections.CheckAddresses(map[string]*oauth2.Config{"github": {RedirectURL: tt.redirect}}, tt.back)
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("CheckAddresses(%q, %q) = %v, want an error naming %q", tt.redirect, tt.back, err, tt.want)
		}
	}
}
