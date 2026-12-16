// Package apitest serves the API to the tests of its routes. Only tests import
// it.
package apitest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/users"
)

// SignUpBody is a sign-up the description and the server both accept.
const SignUpBody = `{"username":"bob","email":"bob@example.com","password":"password1"}`

// LogInBody logs in the account of SignUpBody.
const LogInBody = `{"username":"bob","password":"password1"}`

// SignedUp serves a database holding bob, unconfirmed, signed up
// with SignUpBody, from a server that requires confirmation or not.
func SignedUp(t *testing.T, requireConfirmation bool) (http.Handler, *gorm.DB) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	accounts := dbtest.UserStore(t, db)
	accounts.RequireConfirmation = requireConfirmation
	h := server.NewHandler(&server.Server{Users: accounts})
	if rec := PostUsers(t, h, SignUpBody); rec.Code != http.StatusCreated {
		t.Fatalf("sign-up: status = %d; body %s", rec.Code, rec.Body)
	}
	return h, db
}

// ConfirmationToken is the token of the link PendingConfirmation gives bob.
const ConfirmationToken = "BOBSCONFIRMATIONTOKEN23456"

// PendingConfirmation serves a database holding bob, unconfirmed, from a
// server that requires confirmation, whose link carries ConfirmationToken
// and works for users.ConfirmationLifetime: what the worker writes once it
// sent the email. The token is fixed, not drawn by IssueConfirmation, so that
// the table of the contract test can carry ConfirmationBody.
func PendingConfirmation(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	h, db := SignedUp(t, true)
	err := db.Exec(`UPDATE account_confirmations
		SET token_hash = sha256(convert_to(?, 'UTF8')), expires_at = now() + make_interval(secs => ?)`,
		ConfirmationToken, users.ConfirmationLifetime.Seconds()).Error
	if err != nil {
		t.Fatal(err)
	}
	return h, db
}

// ConfirmationBody confirms bob's account with the token of his link.
const ConfirmationBody = `{"token":"` + ConfirmationToken + `"}`

// LoggedIn serves a database holding bob, confirmed through his link, and
// returns the answer to bob's login.
func LoggedIn(t *testing.T) (http.Handler, *httptest.ResponseRecorder) {
	t.Helper()
	h, _ := PendingConfirmation(t)
	if rec := Send(t, h, http.MethodPost, "/api/account-confirmations", ConfirmationBody, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("confirmation: status = %d; body %s", rec.Code, rec.Body)
	}
	rec := Send(t, h, http.MethodPost, "/api/sessions", LogInBody, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("log in: status = %d; body %s", rec.Code, rec.Body)
	}
	return h, rec
}

// Send sends a request with body, as JSON, and cookie, when it has them.
func Send(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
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

// SessionCookie returns the session cookie rec sets.
func SessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "area_session" {
			return c
		}
	}
	t.Fatalf("no area_session cookie in %q", rec.Header().Values("Set-Cookie"))
	return nil
}

// WithSessionCookie sends every request to h with a session cookie of value.
func WithSessionCookie(h http.Handler, value string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "area_session", Value: value})
		h.ServeHTTP(w, r)
	})
}

// EmptyDatabase serves a migrated database that holds nothing. It needs one:
// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func EmptyDatabase(t *testing.T) http.Handler {
	t.Helper()
	h, _ := Database(t)
	return h
}

// Database is EmptyDatabase, with the database it serves.
func Database(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	return server.NewHandler(&server.Server{Users: dbtest.UserStore(t, db)}), db
}

// NoDatabase serves a request that must be refused before the store
// touches the database. It is ClosedDatabase: a request that reaches the
// database answers 500, which the status a case expects catches.
func NoDatabase(t *testing.T) http.Handler {
	t.Helper()
	return ClosedDatabase(t)
}

// PostUsers signs up with body.
func PostUsers(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	return Send(t, h, http.MethodPost, "/api/users", body, nil)
}

// ProblemDocument is decoded with plain types, so the expected values come from
// openapi.yaml and not from the generated code under test.
type ProblemDocument struct {
	Type, Code, Title, Detail string
	Status                    int
	Errors                    []struct{ Step, Field, Detail string }
}

// Decode decodes the JSON body as a T, failing t if it cannot.
func Decode[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	return v
}

// DecodeProblem decodes rec, failing t unless it is a problem document
// answered with wantStatus.
func DecodeProblem(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) ProblemDocument {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, wantStatus, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	var p ProblemDocument
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if p.Status != wantStatus {
		t.Errorf("problem status = %d, want %d", p.Status, wantStatus)
	}
	return p
}

// ClosedDatabase serves requests with a database that was never
// connected, then closed: every query fails with "sql: database is closed".
func ClosedDatabase(t *testing.T) http.Handler {
	t.Helper()
	db, err := gorm.Open(postgres.Open("postgres://nobody@127.0.0.1:1/none"), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Close(db)
	return server.NewHandler(&server.Server{Users: dbtest.UserStore(t, db)})
}

// Problem decodes rec as a problem document, failing t unless it is sent as
// application/problem+json.
func Problem(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got)
	}
	var p map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return p
}

// LoadDescription reads back/openapi.yaml at path, the committed file the
// clients are generated from, and checks it is a valid OpenAPI
// description. It fails when the file describes no path: the loader returns no
// error for a file it read as empty, and an empty description would make every
// check against it pass while checking nothing.
func LoadDescription(t *testing.T, path string) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile(path)
	if err != nil {
		t.Fatalf("loading %s: %v", path, err)
	}
	if err := doc.Validate(t.Context()); err != nil {
		t.Fatalf("%s is not a valid OpenAPI description: %v", path, err)
	}
	if doc.Paths.Len() == 0 {
		t.Fatalf("%s describes no path", path)
	}
	return doc
}
