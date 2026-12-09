package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/users"
)

// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func newUsersHandler(t *testing.T) http.Handler {
	t.Helper()
	return NewHandler(&Server{Users: users.NewStore(dbtest.MigratedDB(t))})
}

// noDatabaseHandler serves a request that must be refused before the store
// touches the database: one that reaches it panics on the nil connection.
func noDatabaseHandler() http.Handler {
	return NewHandler(&Server{Users: users.NewStore(nil)})
}

func postUsers(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

// problem is decoded with plain types, so the expected values come from
// openapi.yaml and not from the generated code under test.
type problem struct {
	Type, Code, Title, Detail string
	Status                    int
	Errors                    []struct{ Field, Detail string }
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) problem {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, wantStatus, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	var p problem
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if p.Status != wantStatus {
		t.Errorf("problem status = %d, want %d", p.Status, wantStatus)
	}
	return p
}

func TestCreateUserAnswers201WithTheUnconfirmedAccount(t *testing.T) {
	t.Parallel()
	h := newUsersHandler(t)
	password := "correct horse"
	rec := postUsers(t, h, `{"username":" tristan ","email":"t@example.com","password":"`+password+`"}`)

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
	h := newUsersHandler(t)
	if rec := postUsers(t, h, `{"username":"bob","email":"bob@example.com","password":"password1"}`); rec.Code != http.StatusCreated {
		t.Fatalf("first sign-up: status = %d; body %s", rec.Code, rec.Body)
	}
	cases := []struct{ name, body, wantType, wantCode string }{
		{"username", `{"username":"Bob","email":"other@example.com","password":"password1"}`, "urn:area:problem:user.username_taken", "user.username_taken"},
		{"email", `{"username":"alice","email":"BOB@example.com","password":"password1"}`, "urn:area:problem:user.email_taken", "user.email_taken"},
	}
	for _, c := range cases {
		p := decodeProblem(t, postUsers(t, h, c.body), http.StatusConflict)
		if p.Type != c.wantType || p.Code != c.wantCode {
			t.Errorf("%s: type %q, code %q; want %q, %q", c.name, p.Type, p.Code, c.wantType, c.wantCode)
		}
	}
}

func TestCreateUserAnswers422NamingTheFieldWithoutItsValue(t *testing.T) {
	t.Parallel()
	h := noDatabaseHandler()
	cases := []struct{ name, body, wantField, secret string }{
		{"password too short", `{"username":"bob","email":"bob@example.com","password":"seven77"}`, "password", "seven77"},
		{"password missing", `{"username":"bob","email":"bob@example.com"}`, "password", ""},
		{"username with a space", `{"username":"bo b","email":"bob@example.com","password":"password1"}`, "username", ""},
		{"email with a display name", `{"username":"bob","email":"Bob <bob@example.com>","password":"password1"}`, "email", ""},
	}
	for _, c := range cases {
		p := decodeProblem(t, postUsers(t, h, c.body), http.StatusUnprocessableEntity)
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
	h := noDatabaseHandler()
	padding := strings.Repeat("a", maxBodyBytes)
	cases := map[string]string{
		"empty body":          ``,
		"not JSON":            `username=bob`,
		"username as number":  `{"username":42,"email":"bob@example.com","password":"password1"}`,
		"body over the limit": `{"username":"bob","email":"bob@example.com","password":"password1","x":"` + padding + `"}`,
	}
	for name, body := range cases {
		p := decodeProblem(t, postUsers(t, h, body), http.StatusBadRequest)
		if p.Type != "urn:area:problem:request.malformed" || p.Code != "request.malformed" {
			t.Errorf("%s: type %q, code %q; want urn:area:problem:request.malformed, request.malformed", name, p.Type, p.Code)
		}
	}
}

// closedDatabaseHandler serves requests with a database that was never
// connected, then closed: every query fails with "sql: database is closed".
func closedDatabaseHandler(t *testing.T) http.Handler {
	t.Helper()
	db, err := gorm.Open(postgres.Open("postgres://nobody@127.0.0.1:1/none"), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Close(db)
	return NewHandler(&Server{Users: users.NewStore(db)})
}

func TestCreateUserAnswers500WithoutTheInternalReason(t *testing.T) {
	t.Parallel()
	h := closedDatabaseHandler(t)

	rec := postUsers(t, h, `{"username":"bob","email":"bob@example.com","password":"password1"}`)
	raw := rec.Body.Bytes()
	p := decodeProblem(t, rec, http.StatusInternalServerError)
	if p.Type != "urn:area:problem:server.internal" || p.Code != "server.internal" || bytes.Contains(raw, []byte("sql")) {
		t.Errorf("body %s, want the internal problem without the database error", raw)
	}
}
