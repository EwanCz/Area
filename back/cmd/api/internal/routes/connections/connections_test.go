package connections_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/internal/connections"
)

const path = apitest.ConnectionsPath

// item is decoded with plain types, so the expected values come from
// openapi.yaml and not from the generated code under test.
type item struct {
	Service, Status string
	Reason          *string
	ConnectedAt     time.Time
}

func list(t *testing.T, h http.Handler) []item {
	t.Helper()
	rec := apitest.Send(t, h, http.MethodGet, path, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: status = %d; body %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("the answer holds a token: %s", rec.Body)
	}
	var body struct{ Items []item }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Items
}

func disconnect(t *testing.T, h http.Handler, service string) {
	t.Helper()
	if rec := apitest.Send(t, h, http.MethodDelete, path+"/"+service, "", nil); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE %s: status = %d, want 204; body %s", service, rec.Code, rec.Body)
	}
}

// fakeRevoker records the connections it is asked to revoke, and answers with
// what answer returns, if any.
type fakeRevoker struct {
	revoked []connections.Connection
	answer  func(ctx context.Context) error
}

func (f *fakeRevoker) Revoke(ctx context.Context, c connections.Connection) error {
	f.revoked = append(f.revoked, c)
	if f.answer == nil {
		return nil
	}
	return f.answer(ctx)
}

// serve serves a database with a revoker of github.
func serve(t *testing.T, f *fakeRevoker) *apitest.WorkflowsServer {
	t.Helper()
	return apitest.ServeWorkflows(t, server.Server{Revokers: map[string]connections.Revoker{"github": f}})
}

func TestAUserWithoutConnectionListsAnEmptyArray(t *testing.T) {
	t.Parallel()
	rec := apitest.Send(t, apitest.AsBob(t), http.MethodGet, path, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("status = %d; body %s; want 200 and \"items\":[]", rec.Code, rec.Body)
	}
}

func TestListShowsTheStateOfTheConnectionsOfItsUser(t *testing.T) {
	t.Parallel()
	s := apitest.NewWorkflowsServer(t)
	bob, eve := s.As("bob"), s.As("eve")
	s.Connect("bob", "gmail")
	if got := list(t, bob); len(got) != 1 || got[0].Service != "gmail" {
		t.Errorf("bob lists %+v, want gmail", got)
	}
	s.Break("bob", "provider.refused")
	s.Connect("bob", "github")
	s.Connect("eve", "discord")

	got := list(t, bob)
	if len(got) != 2 || got[0].Service != "github" || got[1].Service != "gmail" {
		t.Fatalf("bob lists %+v, want github then gmail", got)
	}
	github, gmail := got[0], got[1]
	if github.Status != "connected" || github.Reason != nil || time.Since(github.ConnectedAt).Abs() > time.Hour {
		t.Errorf("github = %+v, want connected a moment ago, without a reason", github)
	}
	if gmail.Status != "broken" || gmail.Reason == nil || *gmail.Reason != "provider.refused" {
		t.Errorf("gmail = %+v, want broken with its reason", gmail)
	}
	if got := list(t, eve); len(got) != 1 || got[0].Service != "discord" {
		t.Errorf("eve lists %+v, want discord only", got)
	}
}

func TestDisconnectRevokesAndDeletesOnce(t *testing.T) {
	t.Parallel()
	var f fakeRevoker
	s := serve(t, &f)
	bob := s.As("bob")
	s.Connect("bob", "github")
	s.Connect("bob", "gmail")
	disconnect(t, bob, "github")
	disconnect(t, bob, "github") // already gone
	if got := list(t, bob); len(got) != 1 || got[0].Service != "gmail" {
		t.Errorf("after the disconnection bob lists %+v, want gmail only", got)
	}
	if len(f.revoked) != 1 || f.revoked[0].AccessToken != "access-secret" {
		t.Errorf("%d revocations, want one, of the token stored", len(f.revoked))
	}
}

func TestDisconnectAServiceWithoutRevocation(t *testing.T) {
	t.Parallel()
	var f fakeRevoker
	s := serve(t, &f)
	bob := s.As("bob")
	s.Connect("bob", "discord")
	disconnect(t, bob, "discord")
	if got := list(t, bob); len(got) != 0 || len(f.revoked) != 0 {
		t.Errorf("bob lists %+v after %d revocations at another provider; want nothing, none", got, len(f.revoked))
	}
}

func TestDisconnectLeavesTheConnectionOfAnotherUser(t *testing.T) {
	t.Parallel()
	var f fakeRevoker
	s := serve(t, &f)
	bob, eve := s.As("bob"), s.As("eve")
	s.Connect("bob", "github")
	disconnect(t, eve, "github")
	if got := list(t, bob); len(got) != 1 || len(f.revoked) != 0 {
		t.Errorf("after eve's request bob lists %+v, with %d revocations; want github, none", got, len(f.revoked))
	}
}

// PostgreSQL refuses U+0000 and invalid UTF-8, so these must not reach it.
func TestDisconnectAServiceThatCannotExist(t *testing.T) {
	t.Parallel()
	bob := apitest.AsBob(t)
	for _, service := range []string{"%00", "git%00hub", "%ff", "GitHub", "git%2Fhub", "nope", strings.Repeat("a", 10000)} {
		disconnect(t, bob, service)
	}
}

// The provider is down, or too slow: the user is disconnected all the same,
// and the log says so without the token. Not parallel: it replaces the logger.
func TestARevocationThatFailsIsLoggedAndDisconnectsAnyway(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	answers := map[string]func(context.Context) error{
		"the provider answers 500": func(context.Context) error { return errors.New("the provider answered 500") },
		"the provider never answers": func(ctx context.Context) error {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) > 5*time.Second {
				t.Errorf("deadline = %v, %v; want at most 5 s", deadline, ok)
			}
			return context.DeadlineExceeded
		},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			s := serve(t, &fakeRevoker{answer: answer})
			bob := s.As("bob")
			s.Connect("bob", "github")
			logs.Reset()
			disconnect(t, bob, "github")
			if got := list(t, bob); len(got) != 0 {
				t.Errorf("bob still lists %+v", got)
			}
			if got := logs.String(); !strings.Contains(got, "token not revoked") || !strings.Contains(got, "service=github") || strings.Contains(got, "secret") {
				t.Errorf("logs = %q, want the failure of github without a token", got)
			}
		})
	}
}

// Once the tokens are deleted, nobody else can revoke them: a client that
// leaves must not stop it.
func TestAClientThatLeavesDoesNotStopTheRevocation(t *testing.T) {
	t.Parallel()
	ctx, leave := context.WithCancel(t.Context())
	var during error
	f := fakeRevoker{answer: func(ctx context.Context) error {
		leave()
		during = ctx.Err()
		return nil
	}}
	s := serve(t, &f)
	bob := s.As("bob")
	s.Connect("bob", "github")
	bob.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodDelete, path+"/github", nil))
	if len(f.revoked) != 1 || during != nil {
		t.Errorf("%d revocations, context error %v; want one, not cancelled", len(f.revoked), during)
	}
}

func TestADatabaseThatFailsDisconnectsNothing(t *testing.T) {
	t.Parallel()
	var f fakeRevoker
	s := serve(t, &f)
	bob := s.As("bob")
	s.Exec("DROP TABLE connections")
	for _, c := range []struct{ method, path string }{{http.MethodGet, path}, {http.MethodDelete, path + "/github"}} {
		rec := apitest.Send(t, bob, c.method, c.path, "", nil)
		if p := apitest.DecodeProblem(t, rec, http.StatusInternalServerError); p.Code != "server.internal" {
			t.Errorf("%s: code = %s, want server.internal", c.method, p.Code)
		}
	}
	if len(f.revoked) != 0 {
		t.Error("a token was revoked although its deletion failed")
	}
}
