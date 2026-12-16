package users_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
)

func TestCreateUserAnswers201WithTheUnconfirmedAccount(t *testing.T) {
	t.Parallel()
	h := apitest.EmptyDatabase(t)
	password := "correct horse"
	rec := apitest.PostUsers(t, h, `{"username":" tristan ","email":"t@example.com","password":"`+password+`"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/api/users/me" {
		t.Errorf("Location = %q, want /api/users/me", got)
	}
	if strings.Contains(rec.Body.String(), password) || strings.Contains(rec.Body.String(), "argon2") {
		t.Errorf("body %s holds the password or its hash", rec.Body)
	}
	var body struct {
		ID, Username, Email, CreatedAt string
		Confirmed                      *bool
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.ID == "" || body.Username != "tristan" || body.Email != "t@example.com" ||
		body.Confirmed == nil || *body.Confirmed || body.CreatedAt == "" {
		t.Errorf("body = %+v, want the account tristan, t@example.com, confirmed false", body)
	}
}

func TestCreateUserAnswers409ForATakenUsernameOrEmail(t *testing.T) {
	t.Parallel()
	h := apitest.EmptyDatabase(t)
	if rec := apitest.PostUsers(t, h, `{"username":"bob","email":"bob@example.com","password":"password1"}`); rec.Code != http.StatusCreated {
		t.Fatalf("first sign-up: status = %d; body %s", rec.Code, rec.Body)
	}
	cases := []struct{ name, body, wantType, wantCode string }{
		{"username", `{"username":"Bob","email":"other@example.com","password":"password1"}`, "urn:area:problem:user.username_taken", "user.username_taken"},
		{"email", `{"username":"alice","email":"BOB@example.com","password":"password1"}`, "urn:area:problem:user.email_taken", "user.email_taken"},
	}
	for _, c := range cases {
		p := apitest.DecodeProblem(t, apitest.PostUsers(t, h, c.body), http.StatusConflict)
		if p.Type != c.wantType || p.Code != c.wantCode {
			t.Errorf("%s: type %q, code %q; want %q, %q", c.name, p.Type, p.Code, c.wantType, c.wantCode)
		}
	}
}

func TestCreateUserAnswers422NamingTheFieldWithoutItsValue(t *testing.T) {
	t.Parallel()
	h := apitest.NoDatabase(t)
	cases := []struct{ name, body, wantField, secret string }{
		{"password too short", `{"username":"bob","email":"bob@example.com","password":"seven77"}`, "password", "seven77"},
		{"password missing", `{"username":"bob","email":"bob@example.com"}`, "password", ""},
		{"username with a space", `{"username":"bo b","email":"bob@example.com","password":"password1"}`, "username", ""},
		{"email with a display name", `{"username":"bob","email":"Bob <bob@example.com>","password":"password1"}`, "email", ""},
	}
	for _, c := range cases {
		p := apitest.DecodeProblem(t, apitest.PostUsers(t, h, c.body), http.StatusUnprocessableEntity)
		if p.Type != "urn:area:problem:user.invalid" || p.Code != "user.invalid" ||
			len(p.Errors) != 1 || p.Errors[0].Field != c.wantField || p.Errors[0].Detail == "" {
			t.Errorf("%s: problem = %+v, want user.invalid with one error on %s with a detail", c.name, p, c.wantField)
		}
		if c.secret != "" && strings.Contains(fmt.Sprint(p), c.secret) {
			t.Errorf("%s: problem %+v repeats the password", c.name, p)
		}
	}
}

func TestCreateUserAnswers400ForABodyThatIsNotTheExpectedJSON(t *testing.T) {
	t.Parallel()
	h := apitest.NoDatabase(t)
	padding := strings.Repeat("a", 64<<10) // the limit of a request body
	cases := map[string]string{
		"empty body":          ``,
		"not JSON":            `username=bob`,
		"username as number":  `{"username":42,"email":"bob@example.com","password":"password1"}`,
		"body over the limit": `{"username":"bob","email":"bob@example.com","password":"password1","x":"` + padding + `"}`,
	}
	for name, body := range cases {
		p := apitest.DecodeProblem(t, apitest.PostUsers(t, h, body), http.StatusBadRequest)
		if p.Type != "urn:area:problem:request.malformed" || p.Code != "request.malformed" {
			t.Errorf("%s: type %q, code %q; want urn:area:problem:request.malformed, request.malformed", name, p.Type, p.Code)
		}
	}
}

func TestCreateUserAnswers500WithoutTheInternalReason(t *testing.T) {
	t.Parallel()
	h := apitest.ClosedDatabase(t)

	rec := apitest.PostUsers(t, h, `{"username":"bob","email":"bob@example.com","password":"password1"}`)
	raw := rec.Body.Bytes()
	p := apitest.DecodeProblem(t, rec, http.StatusInternalServerError)
	if p.Type != "urn:area:problem:server.internal" || p.Code != "server.internal" || bytes.Contains(raw, []byte("sql")) {
		t.Errorf("body %s, want the internal problem without the database error", raw)
	}
}

func TestGetMeAnswersTheAccountOfTheSession(t *testing.T) {
	t.Parallel()
	h, login := apitest.LoggedIn(t)
	c := apitest.SessionCookie(t, login)

	rec := apitest.Send(t, h, http.MethodGet, "/api/users/me", "", c)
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
	h, login := apitest.LoggedIn(t)
	c := apitest.SessionCookie(t, login)
	if rec := apitest.Send(t, h, http.MethodDelete, "/api/sessions/current", "", c); rec.Code != http.StatusNoContent {
		t.Fatalf("log out: status = %d; body %s", rec.Code, rec.Body)
	}

	for name, cookie := range map[string]*http.Cookie{
		"no cookie":            nil,
		"an unknown token":     {Name: "area_session", Value: "not a token"},
		"a token after logout": c,
	} {
		p := apitest.DecodeProblem(t, apitest.Send(t, h, http.MethodGet, "/api/users/me", "", cookie), http.StatusUnauthorized)
		if p.Type != "urn:area:problem:auth.session_required" || p.Code != "auth.session_required" {
			t.Errorf("%s: problem = %+v, want auth.session_required", name, p)
		}
	}
}

func TestTheLinkConfirmsTheAccountOnceThenItsUserLogsIn(t *testing.T) {
	t.Parallel()
	h, _ := apitest.PendingConfirmation(t)
	logIn := func() int { return apitest.Send(t, h, http.MethodPost, "/api/sessions", apitest.LogInBody, nil).Code }
	if got := logIn(); got != http.StatusForbidden {
		t.Fatalf("login before confirming: status = %d, want 403", got)
	}

	rec := apitest.Send(t, h, http.MethodPost, "/api/account-confirmations", apitest.ConfirmationBody, nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("confirmation: status = %d, body %q; want 204 and no body", rec.Code, rec.Body)
	}
	if got := logIn(); got != http.StatusCreated {
		t.Errorf("login after confirming: status = %d, want 201", got)
	}
	again := apitest.Send(t, h, http.MethodPost, "/api/account-confirmations", apitest.ConfirmationBody, nil)
	if p := apitest.DecodeProblem(t, again, http.StatusNotFound); p.Code != "confirmation.not_found" {
		t.Errorf("second confirmation: code %q, want confirmation.not_found", p.Code)
	}
}

func TestANewLinkIsAnsweredTheSameForAnyAccount(t *testing.T) {
	t.Parallel()
	h, db := apitest.SignedUp(t, true)
	for _, email := range []string{"bob@example.com", "nobody@example.com", "not an address"} {
		rec := apitest.Send(t, h, http.MethodPost, "/api/confirmation-emails", fmt.Sprintf(`{"email":%q}`, email), nil)
		if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
			t.Errorf("%s: status = %d, body %q; want 202 and no body", email, rec.Code, rec.Body)
		}
	}
	// bob asked within a minute of his sign-up: only its email is queued.
	var n int64
	if err := db.Table("river_job").Where("kind = 'send-confirmation'").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d confirmation emails queued, want 1", n)
	}
}

func TestTheEmailOfTheSignUpIsInTheLanguageOfTheRequest(t *testing.T) {
	t.Parallel()
	for header, want := range map[string]string{"": "en", "fr-FR,fr;q=0.9,en;q=0.8": "fr", "de": "en"} {
		h, db := apitest.Database(t)
		req := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(apitest.SignUpBody))
		req.Header.Set("Content-Type", "application/json")
		if header != "" {
			req.Header.Set("Accept-Language", header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("Accept-Language %q: status = %d; body %s", header, rec.Code, rec.Body)
		}
		var languages []string
		if err := db.Raw("SELECT args->>'language' FROM river_job WHERE kind = 'send-confirmation'").Scan(&languages).Error; err != nil {
			t.Fatal(err)
		}
		if len(languages) != 1 || languages[0] != want {
			t.Errorf("Accept-Language %q: languages of the jobs = %q, want [%s]", header, languages, want)
		}
	}
}
