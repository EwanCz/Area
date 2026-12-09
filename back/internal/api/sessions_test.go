package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/users"
	"gorm.io/gorm"
)

const logInBody = `{"username":"bob","password":"password1"}`

// newSignedUpHandler serves a database holding bob, unconfirmed, signed up
// with signUpBody, from a server that requires confirmation or not.
func newSignedUpHandler(t *testing.T, requireConfirmation bool) (http.Handler, *gorm.DB) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	accounts := users.NewStore(db)
	accounts.RequireConfirmation = requireConfirmation
	h := NewHandler(&Server{Users: accounts})
	if rec := postUsers(t, h, signUpBody); rec.Code != http.StatusCreated {
		t.Fatalf("sign-up: status = %d; body %s", rec.Code, rec.Body)
	}
	return h, db
}

// newLoggedInHandler serves a database holding bob, confirmed, and returns the
// answer to bob's login.
func newLoggedInHandler(t *testing.T) (http.Handler, *httptest.ResponseRecorder) {
	t.Helper()
	h, db := newSignedUpHandler(t, true)
	// The confirmation route belongs to another issue: the test sets the
	// column it will set.
	if err := db.Exec("UPDATE users SET confirmed_at = now()").Error; err != nil {
		t.Fatal(err)
	}
	rec := send(t, h, http.MethodPost, "/api/sessions", logInBody, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("log in: status = %d; body %s", rec.Code, rec.Body)
	}
	return h, rec
}

func send(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookieOf(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "area_session" {
			return c
		}
	}
	t.Fatalf("no area_session cookie in %q", rec.Header().Values("Set-Cookie"))
	return nil
}

// withSessionCookie sends every request to h with a session cookie of value.
func withSessionCookie(h http.Handler, value string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "area_session", Value: value})
		h.ServeHTTP(w, r)
	})
}

func TestCreateSessionSetsAnHttpOnlyCookieOfSevenDays(t *testing.T) {
	t.Parallel()
	_, rec := newLoggedInHandler(t)

	if c := sessionCookieOf(t, rec); c.Value == "" || c.Path != "/api" || c.MaxAge != 7*24*60*60 ||
		!c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie = %+v, want a token, Path=/api, Max-Age=604800, HttpOnly, Secure, SameSite=Lax", c)
	}
}

func TestCreateSessionAnswersTheSessionWithoutItsToken(t *testing.T) {
	t.Parallel()
	_, rec := newLoggedInHandler(t)

	if got := rec.Header().Get("Location"); got != "/api/sessions/current" {
		t.Errorf("Location = %q, want /api/sessions/current", got)
	}
	token := sessionCookieOf(t, rec).Value
	if strings.Contains(rec.Body.String(), token) {
		t.Errorf("body %s holds the session token", rec.Body)
	}
	var body struct {
		User      struct{ Username string }
		ExpiresAt time.Time
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if want := time.Now().Add(7 * 24 * time.Hour); body.User.Username != "bob" || body.ExpiresAt.Sub(want).Abs() > time.Minute {
		t.Errorf("body = %+v, want bob and an expiry 7 days from now", body)
	}
}

func TestCreateSessionAnswersTheSame401ForAnUnknownUsernameAndAWrongPassword(t *testing.T) {
	t.Parallel()
	h, _ := newLoggedInHandler(t)

	var bodies []string
	for _, body := range []string{
		`{"username":"alice","password":"password1"}`,
		`{"username":"bob","password":"password2"}`,
	} {
		rec := send(t, h, http.MethodPost, "/api/sessions", body, nil)
		if len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: a refused login sets %q", body, rec.Header().Values("Set-Cookie"))
		}
		bodies = append(bodies, rec.Body.String())
		p := decodeProblem(t, rec, http.StatusUnauthorized)
		if p.Type != "urn:area:problem:auth.invalid_credentials" || p.Code != "auth.invalid_credentials" {
			t.Errorf("%s: problem = %+v, want auth.invalid_credentials", body, p)
		}
	}
	if bodies[0] != bodies[1] {
		t.Errorf("the answers differ:\n%s\n%s", bodies[0], bodies[1])
	}
}

func TestCreateSessionAnswers403ForAnUnconfirmedAccountWhenConfirmationIsRequired(t *testing.T) {
	t.Parallel()
	h, _ := newSignedUpHandler(t, true)

	p := decodeProblem(t, send(t, h, http.MethodPost, "/api/sessions", logInBody, nil), http.StatusForbidden)
	if p.Type != "urn:area:problem:auth.account_unconfirmed" || p.Code != "auth.account_unconfirmed" {
		t.Errorf("problem = %+v, want auth.account_unconfirmed", p)
	}
}

func TestCreateSessionLetsAnUnconfirmedAccountInWhenConfirmationIsNotRequired(t *testing.T) {
	t.Parallel()
	h, _ := newSignedUpHandler(t, false)

	rec := send(t, h, http.MethodPost, "/api/sessions", logInBody, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, http.StatusCreated, rec.Body)
	}
	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if s.User.Username != "bob" || s.User.Confirmed {
		t.Errorf("session user = %+v, want bob, unconfirmed", s.User)
	}
	sessionCookieOf(t, rec)
}

func TestGetMeAnswersTheAccountOfTheSession(t *testing.T) {
	t.Parallel()
	h, login := newLoggedInHandler(t)
	c := sessionCookieOf(t, login)

	rec := send(t, h, http.MethodGet, "/api/users/me", "", c)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	var me struct {
		Username  string
		Confirmed bool
	}
	if err := json.NewDecoder(rec.Body).Decode(&me); err != nil {
		t.Fatal(err)
	}
	if me.Username != "bob" || !me.Confirmed {
		t.Errorf("me = %+v, want bob, confirmed", me)
	}
}

func TestGetMeAnswers401WithoutALiveSession(t *testing.T) {
	t.Parallel()
	h, login := newLoggedInHandler(t)
	c := sessionCookieOf(t, login)
	if rec := send(t, h, http.MethodDelete, "/api/sessions/current", "", c); rec.Code != http.StatusNoContent {
		t.Fatalf("log out: status = %d; body %s", rec.Code, rec.Body)
	}

	for name, cookie := range map[string]*http.Cookie{
		"no cookie":            nil,
		"an unknown token":     {Name: "area_session", Value: "not a token"},
		"a token after logout": c,
	} {
		p := decodeProblem(t, send(t, h, http.MethodGet, "/api/users/me", "", cookie), http.StatusUnauthorized)
		if p.Type != "urn:area:problem:auth.session_required" || p.Code != "auth.session_required" {
			t.Errorf("%s: problem = %+v, want auth.session_required", name, p)
		}
	}
}

func TestDeleteSessionDropsTheCookieEvenWithoutASession(t *testing.T) {
	t.Parallel()
	rec := send(t, noDatabaseHandler(t), http.MethodDelete, "/api/sessions/current", "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body %s", rec.Code, rec.Body)
	}
	c := sessionCookieOf(t, rec)
	if c.Value != "" || c.MaxAge >= 0 || c.Path != "/api" {
		t.Errorf("cookie = %+v, want an empty one that expires now, on /api", c)
	}
}

// publicOperations must name exactly the operations openapi.yaml marks
// `security: []`, in the case the generated code gives them.
func TestPublicOperationsAreThoseOpenAPIDeclaresPublic(t *testing.T) {
	doc := loadDescription(t)
	var want []string
	for _, item := range doc.Paths.Map() {
		for _, op := range item.Operations() {
			if op.Security != nil && len(*op.Security) == 0 {
				want = append(want, strings.ToUpper(op.OperationID[:1])+op.OperationID[1:])
			}
		}
	}
	var got []string
	for id := range publicOperations {
		got = append(got, id)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("publicOperations = %v, want the operations with security: [] %v", got, want)
	}
}
