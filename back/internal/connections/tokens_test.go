package connections_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

// provider is the token endpoint of the service "github".
type provider struct {
	calls  atomic.Int32
	url    string
	answer atomic.Value // an http.HandlerFunc
}

func newProvider(t *testing.T, answer http.HandlerFunc) *provider {
	t.Helper()
	p := &provider{}
	p.answer.Store(answer)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.calls.Add(1)
		p.answer.Load().(http.HandlerFunc)(w, r)
	}))
	t.Cleanup(server.Close)
	p.url = server.URL
	return p
}

func (p *provider) tokens(t *testing.T, db *gorm.DB) *connections.Tokens {
	t.Helper()
	return p.tokensCalling(t, db, httpclient.New(httpclient.Defaults))
}

// tokensCalling is tokens with the shared client client.
func (p *provider) tokensCalling(t *testing.T, db *gorm.DB, client *http.Client) *connections.Tokens {
	t.Helper()
	return connections.NewTokens(dbtest.Connections(t, db), map[string]*oauth2.Config{"github": {
		ClientID: "id", ClientSecret: "client-secret",
		Endpoint: oauth2.Endpoint{TokenURL: p.url, AuthStyle: oauth2.AuthStyleInParams},
	}}, client)
}

// endlessBody answers 200 with its headers at once and a body that never
// ends.
func endlessBody(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", "1000")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, `{"access_token":`)
	w.(http.Flusher).Flush()
	<-r.Context().Done()
}

// answers returns a token endpoint that always answers status and body.
func answers(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}
}

const newTokens = `{"access_token":"access-new","refresh_token":"refresh-new","token_type":"bearer","expires_in":3600}`

// connectExpiring saves a connection of user to github whose access token expires in
// left, with a refresh token unless refresh is empty.
func connectExpiring(t *testing.T, db *gorm.DB, user uuid.UUID, left time.Duration, refresh, scopes string) {
	t.Helper()
	at := time.Now().Add(left)
	c := connections.Connection{UserID: user, Service: "github", AccessToken: "access-old", ExpiresAt: &at, Scopes: scopes}
	if refresh != "" {
		c.RefreshToken = &refresh
	}
	if _, err := dbtest.Connections(t, db).Save(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

// stored reads the connection of user to github with its tokens.
func stored(t *testing.T, db *gorm.DB, user uuid.UUID) connections.Connection {
	t.Helper()
	var c connections.Connection
	if err := db.Where("user_id = ? AND service = 'github'", user).Take(&c).Error; err != nil {
		t.Fatal(err)
	}
	if err := testCipher(t).OpenTokens(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func text(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestTokenOfAnExpiredConnectionIsRefreshedAndSaved(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, answer, wantRefresh string }{
		{"the provider rotates the refresh token", newTokens, "refresh-new"},
		{"the provider keeps the refresh token", `{"access_token":"access-new","expires_in":3600}`, "refresh-old"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, db, bob, eve := newStore(t)
			connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
			connectExpiring(t, db, eve, -time.Hour, "refresh-eve", "")
			var grant, sent string
			p := newProvider(t, func(w http.ResponseWriter, r *http.Request) {
				grant, sent = r.PostFormValue("grant_type"), r.PostFormValue("refresh_token")
				answers(200, tt.answer)(w, r)
			})
			tokens := p.tokens(t, db)

			got, err := tokens.Token(t.Context(), bob, "github")
			if err != nil || got != "access-new" {
				t.Fatalf("Token() = %q, %v; want access-new", got, err)
			}
			if grant != "refresh_token" || sent != "refresh-old" {
				t.Errorf("sent the grant %q with %q, want refresh_token with refresh-old", grant, sent)
			}
			c := stored(t, db, bob)
			if c.AccessToken != "access-new" || text(c.RefreshToken) != tt.wantRefresh || c.BrokenReason != nil {
				t.Errorf("saved %q, %q, broken %s", c.AccessToken, text(c.RefreshToken), text(c.BrokenReason))
			}
			if left := time.Until(*c.ExpiresAt); left < 59*time.Minute || left > time.Hour {
				t.Errorf("saved a token that expires in %s, want an hour", left)
			}
			if got := stored(t, db, eve).AccessToken; got != "access-old" {
				t.Errorf("eve's token became %q", got)
			}
			if got, err := tokens.Token(t.Context(), bob, "github"); got != "access-new" || err != nil || p.calls.Load() != 1 {
				t.Errorf("second Token() = %q, %v after %d refreshes; want the saved token, 1", got, err, p.calls.Load())
			}
		})
	}
}

// GitHub answers in a form unless asked for JSON, and may stop expiring tokens.
func TestARefreshThatGivesATokenWithoutExpiryIsSaved(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "repo,user")
	p := newProvider(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
		_, _ = fmt.Fprint(w, "access_token=access-new&scope=user%2Crepo&token_type=bearer")
	})
	if got, err := p.tokens(t, db).Token(t.Context(), bob, "github"); got != "access-new" || err != nil {
		t.Fatalf("Token() = %q, %v; want access-new", got, err)
	}
	if c := stored(t, db, bob); c.ExpiresAt != nil || c.BrokenReason != nil {
		t.Errorf("saved expiry %v, broken %s; want neither", c.ExpiresAt, text(c.BrokenReason))
	}
}

// A token is refreshed from one minute before it expires.
func TestTokenIsRefreshedOnlyCloseToItsExpiry(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		left    time.Duration
		refresh string
		want    string
	}{
		{"65 s left", 65 * time.Second, "refresh-old", "access-old"},
		{"55 s left", 55 * time.Second, "refresh-old", "access-new"},
		{"55 s left without a refresh token", 55 * time.Second, "", "access-old"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, db, bob, _ := newStore(t)
			connectExpiring(t, db, bob, tt.left, tt.refresh, "")
			p := newProvider(t, answers(200, newTokens))
			if got, err := p.tokens(t, db).Token(t.Context(), bob, "github"); got != tt.want || err != nil {
				t.Errorf("Token() = %q, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestATokenThatNeverExpiresIsNotRefreshed(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	connect(t, db, bob, "github")
	p := newProvider(t, answers(200, newTokens))
	if got, err := p.tokens(t, db).Token(t.Context(), bob, "github"); got != "access-github" || err != nil || p.calls.Load() != 0 {
		t.Errorf("Token() = %q, %v after %d refreshes; want access-github, 0", got, err, p.calls.Load())
	}
}

func TestTokenOfAMissingConnectionIsBlocked(t *testing.T) {
	t.Parallel()
	_, db, bob, eve := newStore(t)
	connect(t, db, eve, "github")
	p := newProvider(t, answers(200, newTokens))
	got, err := p.tokens(t, db).Token(t.Context(), bob, "github")
	if got != "" || !errors.Is(err, connections.ErrBlocked) || !strings.Contains(err.Error(), "github: connection.missing") {
		t.Errorf("Token() = %q, %v; want blocked, connection.missing", got, err)
	}
}

func TestAConnectionThatCannotBeRefreshedIsMarkedBroken(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, refresh string
		answer        http.HandlerFunc
		want          string
		calls         int32
	}{
		{"a revoked refresh token", "refresh-old", answers(400, `{"error":"invalid_grant"}`), "connection.refresh_refused", 1},
		{"GitHub, which refuses with 200", "refresh-old", answers(200, `{"error":"bad_refresh_token"}`), "connection.refresh_refused", 1},
		{"no refresh token", "", answers(200, newTokens), "connection.expired", 0},
		{"scopes reduced", "refresh-old", answers(200, `{"access_token":"access-new","expires_in":3600,"scope":"read"}`), "connection.scopes_reduced", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store, db, bob, _ := newStore(t)
			connectExpiring(t, db, bob, -time.Hour, tt.refresh, "read write")
			p := newProvider(t, tt.answer)
			tokens := p.tokens(t, db)
			for range 2 { // the second call must not ask the provider again
				got, err := tokens.Token(t.Context(), bob, "github")
				if got != "" || !errors.Is(err, connections.ErrBlocked) || !strings.Contains(err.Error(), "connection.broken ("+tt.want+")") {
					t.Errorf("Token() = %q, %v; want blocked because of %s", got, err, tt.want)
				}
			}
			if p.calls.Load() != tt.calls {
				t.Errorf("asked the provider %d times, want %d", p.calls.Load(), tt.calls)
			}
			if got := text(stored(t, db, bob).BrokenReason); got != tt.want {
				t.Errorf("broken reason = %s, want %s", got, tt.want)
			}
			if err := store.Ready(t.Context(), bob, []string{"github"}); !errors.Is(err, connections.ErrBlocked) {
				t.Errorf("Ready() = %v, want blocked", err)
			}
		})
	}
}

// The tokens the provider gave are kept, so that disconnecting revokes them.
func TestAConnectionWithReducedScopesKeepsItsNewTokens(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "read write")
	p := newProvider(t, answers(200, `{"access_token":"access-new","refresh_token":"refresh-new","scope":"read"}`))
	_, _ = p.tokens(t, db).Token(t.Context(), bob, "github")
	if c := stored(t, db, bob); c.AccessToken != "access-new" || text(c.RefreshToken) != "refresh-new" || c.Scopes != "read" {
		t.Errorf("saved %q, %q, scopes %q", c.AccessToken, text(c.RefreshToken), c.Scopes)
	}
}

// The provider may well repeat the refresh token in an error.
func TestATemporaryFailureBreaksNothingAndShowsNoToken(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]http.HandlerFunc{
		"unavailable":          answers(503, `refresh-old is unlucky`),
		"rate limited":         answers(429, `{"error":"slow_down","error_description":"refresh-old"}`),
		"wrong client secret":  answers(401, `{"error":"invalid_client","error_description":"refresh-old"}`),
		"not JSON":             answers(200, `refresh-old`),
		"no token":             answers(200, `{}`),
		"redirected elsewhere": http.RedirectHandler("/elsewhere", http.StatusTemporaryRedirect).ServeHTTP,
		"hangs":                func(_ http.ResponseWriter, r *http.Request) { _ = r.ParseForm(); <-r.Context().Done() },
		"body never ends":      endlessBody,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, db, bob, _ := newStore(t)
			connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
			p := newProvider(t, answer)
			tokens := p.tokensCalling(t, db, httpclient.New(httpclient.Limits{Connect: time.Second, Request: 300 * time.Millisecond}))
			start := time.Now()
			got, err := tokens.Token(t.Context(), bob, "github")
			if got != "" || err == nil || errors.Is(err, connections.ErrBlocked) {
				t.Fatalf("Token() = %q, %v; want a temporary error", got, err)
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("gave up after %s, want the limit of 300 ms", took)
			}
			if limited := name == "hangs" || name == "body never ends"; limited != strings.Contains(err.Error(), "no complete answer within 300ms (HTTP_REQUEST_TIMEOUT)") {
				t.Errorf("error %q: naming the request limit is %v, want %v", err, !limited, limited)
			}
			if strings.Contains(err.Error(), "refresh-old") || strings.Contains(err.Error(), "client-secret") {
				t.Errorf("the error holds a secret: %v", err)
			}
			if p.calls.Load() != 1 {
				t.Errorf("asked the provider %d times, want 1", p.calls.Load())
			}
			if c := stored(t, db, bob); c.BrokenReason != nil || text(c.RefreshToken) != "refresh-old" {
				t.Errorf("after a temporary failure: broken %s, refresh token %s", text(c.BrokenReason), text(c.RefreshToken))
			}
			p.answer.Store(http.HandlerFunc(answers(200, newTokens)))
			if got, err := tokens.Token(t.Context(), bob, "github"); got != "access-new" || err != nil {
				t.Errorf("once the provider works, Token() = %q, %v; want access-new", got, err)
			}
		})
	}
}

func TestAServiceWithoutAnOAuth2ClientBreaksNothing(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
	got, err := connections.NewTokens(dbtest.Connections(t, db), nil, httpclient.New(httpclient.Defaults)).Token(t.Context(), bob, "github")
	if got != "" || err == nil || errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Token() = %q, %v; want an error that is not ErrBlocked", got, err)
	}
	if c := stored(t, db, bob); c.BrokenReason != nil {
		t.Errorf("the connection broke: %s", *c.BrokenReason)
	}
}

// A second refresh with the same refresh token would be refused by a provider
// that rotates it.
func TestSimultaneousRefreshesAskTheProviderOnce(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
	p := newProvider(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond) // lets the others reach the lock
		if r.PostFormValue("refresh_token") != "refresh-old" {
			answers(400, `{"error":"invalid_grant"}`)(w, r)
			return
		}
		answers(200, newTokens)(w, r)
	})
	tokens := p.tokens(t, db)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if got, err := tokens.Token(t.Context(), bob, "github"); got != "access-new" || err != nil {
				t.Errorf("Token() = %q, %v; want access-new", got, err)
			}
		})
	}
	wg.Wait()
	if p.calls.Load() != 1 {
		t.Errorf("the provider was asked %d times, want 1", p.calls.Load())
	}
}

func TestAConnectionDeletedDuringItsRefreshStaysDeleted(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
	var wg sync.WaitGroup
	var gone *connections.Connection
	p := newProvider(t, func(w http.ResponseWriter, r *http.Request) {
		wg.Go(func() {
			var err error
			if gone, err = store.Delete(t.Context(), bob, "github"); err != nil {
				t.Error(err)
			}
		})
		time.Sleep(200 * time.Millisecond) // lets the deletion reach the lock
		answers(200, newTokens)(w, r)
	})
	if _, err := p.tokens(t, db).Token(t.Context(), bob, "github"); err != nil {
		t.Error(err)
	}
	wg.Wait()
	if got := services(t, store, bob); len(got) != 0 {
		t.Errorf("the deleted connection came back: %v", got)
	}
	if gone == nil || text(gone.RefreshToken) != "refresh-new" {
		t.Errorf("Delete() = %+v, want the refreshed tokens, the ones to revoke", gone)
	}
}

// The old refresh token is dead once the provider answered.
func TestARefreshIsSavedEvenWhenItsCallerGivesUp(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
	ctx, cancel := context.WithCancel(t.Context())
	p := newProvider(t, func(w http.ResponseWriter, r *http.Request) {
		cancel()
		answers(200, newTokens)(w, r)
	})
	_, _ = p.tokens(t, db).Token(ctx, bob, "github")
	if got := text(stored(t, db, bob).RefreshToken); got != "refresh-new" {
		t.Errorf("saved the refresh token %s, want refresh-new", got)
	}
}

// Not parallel: it replaces the default logger, which the queries log to.
func TestAFailedSaveLogsNoToken(t *testing.T) {
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(before)
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "read write")
	// PostgreSQL refuses U+0000, so saving these scopes fails.
	p := newProvider(t, answers(200, `{"access_token":"access-new","refresh_token":"refresh-new","scope":"read\u0000"}`))
	_, err := p.tokens(t, db).Token(t.Context(), bob, "github")
	if err == nil || !strings.Contains(logs.String(), "UPDATE") {
		t.Fatalf("Token() = %v, logs %q; want a failed UPDATE that is logged", err, logs.String())
	}
	for _, secret := range []string{"access-old", "access-new", "refresh-old", "refresh-new", "client-secret"} {
		if strings.Contains(logs.String()+err.Error(), secret) {
			t.Errorf("%s appears in the logs or the error:\n%s\n%v", secret, logs.String(), err)
		}
	}
}

// The wait for the lock (10 s), the call and the save (5 s) must fit the
// budget, whatever HTTP_REQUEST_TIMEOUT is: a budget fixed at 20 s would cut
// a refresh whose call is allowed 15 s.
func TestTheBudgetOfARefreshFollowsTheRequestLimit(t *testing.T) {
	t.Parallel()
	for request, want := range map[time.Duration]time.Duration{
		time.Second:      16 * time.Second,
		15 * time.Second: 30 * time.Second,
		time.Minute:      75 * time.Second,
	} {
		client := httpclient.New(httpclient.Limits{Connect: time.Second, Request: request})
		if got := connections.NewTokens(nil, nil, client).Budget(); got != want {
			t.Errorf("a request limit of %s: budget %s, want %s", request, got, want)
		}
	}
}

func TestARefusedTokenMarksItsConnectionBroken(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	connect(t, db, bob, "github", "gmail")
	connect(t, db, eve, "github")
	tokens := newProvider(t, answers(200, newTokens)).tokens(t, db)

	if err := tokens.Refused(t.Context(), bob, "github", "access-github"); err != nil {
		t.Fatal(err)
	}
	if got := text(stored(t, db, bob).BrokenReason); got != "connection.token_refused" {
		t.Errorf("broken reason = %s, want connection.token_refused", got)
	}
	if err := store.Ready(t.Context(), bob, []string{"github"}); !errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Ready() = %v, want blocked", err)
	}
	// Neither another service of bob nor the same service of another user.
	if err := store.Ready(t.Context(), bob, []string{"gmail"}); err != nil {
		t.Errorf("Ready(gmail) = %v, want nil: only github refused the token", err)
	}
	if err := store.Ready(t.Context(), eve, []string{"github"}); err != nil {
		t.Errorf("Ready() of another user = %v, want nil", err)
	}
}

// A token read before the user connected again must not break the new connection.
func TestARefusedTokenThatNoLongerIsTheStoredOneBreaksNothing(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	connect(t, db, bob, "github")
	tokens := newProvider(t, answers(200, newTokens)).tokens(t, db)

	if err := tokens.Refused(t.Context(), bob, "github", "access-from-before-connecting-again"); err != nil {
		t.Fatal(err)
	}
	if err := store.Ready(t.Context(), bob, []string{"github"}); err != nil {
		t.Errorf("Ready() = %v, want nil: the stored token was not the refused one", err)
	}
}

func TestARefusedTokenOfAMissingOrBrokenConnectionIsNotAnError(t *testing.T) {
	t.Parallel()
	_, db, bob, eve := newStore(t)
	connectExpiring(t, db, eve, -time.Hour, "", "") // breaks as connection.expired when asked for a token
	tokens := newProvider(t, answers(200, newTokens)).tokens(t, db)
	if _, err := tokens.Token(t.Context(), eve, "github"); !errors.Is(err, connections.ErrBlocked) {
		t.Fatalf("Token() = %v, want blocked", err)
	}

	for name, user := range map[string]uuid.UUID{"missing": bob, "already broken": eve} {
		if err := tokens.Refused(t.Context(), user, "github", "access-old"); err != nil {
			t.Errorf("%s: Refused() = %v, want nil", name, err)
		}
	}
	if got := text(stored(t, db, eve).BrokenReason); got != "connection.expired" {
		t.Errorf("broken reason = %s, want connection.expired kept: the first reason is the one the user is shown", got)
	}
}
