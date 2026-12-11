package sessions_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/internal/api"
)

func TestCreateSessionSetsAnHttpOnlyCookieOfSevenDays(t *testing.T) {
	t.Parallel()
	_, rec := apitest.LoggedIn(t)

	if c := apitest.SessionCookie(t, rec); c.Value == "" || c.Path != "/api" || c.MaxAge != 7*24*60*60 ||
		!c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie = %+v, want a token, Path=/api, Max-Age=604800, HttpOnly, Secure, SameSite=Lax", c)
	}
}

func TestCreateSessionAnswersTheSessionWithoutItsToken(t *testing.T) {
	t.Parallel()
	_, rec := apitest.LoggedIn(t)

	if got := rec.Header().Get("Location"); got != "/api/sessions/current" {
		t.Errorf("Location = %q, want /api/sessions/current", got)
	}
	token := apitest.SessionCookie(t, rec).Value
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
	h, _ := apitest.LoggedIn(t)

	var bodies []string
	for _, body := range []string{
		`{"username":"alice","password":"password1"}`,
		`{"username":"bob","password":"password2"}`,
	} {
		rec := apitest.Send(t, h, http.MethodPost, "/api/sessions", body, nil)
		if len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: a refused login sets %q", body, rec.Header().Values("Set-Cookie"))
		}
		bodies = append(bodies, rec.Body.String())
		p := apitest.DecodeProblem(t, rec, http.StatusUnauthorized)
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
	h, _ := apitest.SignedUp(t, true)

	p := apitest.DecodeProblem(t, apitest.Send(t, h, http.MethodPost, "/api/sessions", apitest.LogInBody, nil), http.StatusForbidden)
	if p.Type != "urn:area:problem:auth.account_unconfirmed" || p.Code != "auth.account_unconfirmed" {
		t.Errorf("problem = %+v, want auth.account_unconfirmed", p)
	}
}

func TestCreateSessionLetsAnUnconfirmedAccountInWhenConfirmationIsNotRequired(t *testing.T) {
	t.Parallel()
	h, _ := apitest.SignedUp(t, false)

	rec := apitest.Send(t, h, http.MethodPost, "/api/sessions", apitest.LogInBody, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, http.StatusCreated, rec.Body)
	}
	var s api.Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if s.User.Username != "bob" || s.User.Confirmed {
		t.Errorf("session user = %+v, want bob, unconfirmed", s.User)
	}
	apitest.SessionCookie(t, rec)
}

func TestDeleteSessionDropsTheCookieEvenWithoutASession(t *testing.T) {
	t.Parallel()
	rec := apitest.Send(t, apitest.NoDatabase(t), http.MethodDelete, "/api/sessions/current", "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body %s", rec.Code, rec.Body)
	}
	c := apitest.SessionCookie(t, rec)
	if c.Value != "" || c.MaxAge >= 0 || c.Path != "/api" {
		t.Errorf("cookie = %+v, want an empty one that expires now, on /api", c)
	}
}
