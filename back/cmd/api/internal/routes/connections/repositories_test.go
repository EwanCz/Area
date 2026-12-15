package connections_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	connectionroutes "github.com/EwanCz/Area/back/cmd/api/internal/routes/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/node"
)

const repositoriesPath = path + "/github/repositories"

// lastCall is what the lister was asked for.
type lastCall struct {
	token         string
	limit, offset int
}

// fakeLister answers page, or err, and records its calls.
type fakeLister struct {
	mu    sync.Mutex
	calls []lastCall
	page  connectors.RepositoryPage
	err   error
	// wait, when set, is what a call does before it answers.
	wait func(ctx context.Context)
}

func (f *fakeLister) List(ctx context.Context, in node.Input, limit, offset int) (connectors.RepositoryPage, error) {
	token, err := in.Token(ctx)
	if err != nil {
		return connectors.RepositoryPage{}, err
	}
	f.mu.Lock()
	f.calls = append(f.calls, lastCall{token, limit, offset})
	f.mu.Unlock()
	if f.wait != nil {
		f.wait(ctx)
	}
	return f.page, f.err
}

func (f *fakeLister) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// serveRepositories serves a database whose GitHub is f.
func serveRepositories(t *testing.T, f *fakeLister) *apitest.WorkflowsServer {
	t.Helper()
	return apitest.ServeWorkflows(t, server.Server{GitHubRepositories: f})
}

// problemOf reads the code and the detail of a problem document.
func problemOf(t *testing.T, body string) (code, detail string) {
	t.Helper()
	var p struct{ Code, Detail string }
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatalf("body %s is no problem document: %v", body, err)
	}
	return p.Code, p.Detail
}

// bobWithGitHub serves bob, connected to github.
func bobWithGitHub(t *testing.T, f *fakeLister) (*apitest.WorkflowsServer, http.Handler) {
	t.Helper()
	s := serveRepositories(t, f)
	bob := s.As("bob")
	s.Connect("bob", "github")
	return s, bob
}

func TestTheRepositoriesAreThoseTheListerGivesWithTheirIds(t *testing.T) {
	t.Parallel()
	f := &fakeLister{page: connectors.RepositoryPage{
		Items: []connectors.Repository{{FullName: "octo-org/hello", ID: 71, InstallationID: 7}, {FullName: "octocat/dotfiles", ID: 81, InstallationID: 8}},
		Total: 130,
	}}
	_, bob := bobWithGitHub(t, f)
	rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath+"?limit=2&offset=100", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	// Plain types, so that the names come from openapi.yaml and not from the generated code under test.
	var body struct {
		Items []struct {
			FullName       string
			RepositoryID   int64 `json:"repositoryId"`
			InstallationID int64 `json:"installationId"`
		}
		Total int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 2 || body.Total != 130 {
		t.Fatalf("body = %s, want 2 items of 130", rec.Body)
	}
	if first := body.Items[0]; first.FullName != "octo-org/hello" || first.RepositoryID != 71 || first.InstallationID != 7 {
		t.Errorf("first item = %+v, want octo-org/hello, repository 71, installation 7", first)
	}
	// The lister is asked with the token of the connection of bob, for the page asked.
	if len(f.calls) != 1 || f.calls[0] != (lastCall{apitest.AccessToken, 2, 100}) {
		t.Errorf("calls = %+v, want one with the token of bob, limit 2, offset 100", f.calls)
	}
}

func TestAPageIsOfTwentyFromTheStartByDefault(t *testing.T) {
	t.Parallel()
	f := &fakeLister{}
	_, bob := bobWithGitHub(t, f)
	rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath, "", nil)
	if rec.Code != http.StatusOK || len(f.calls) != 1 || f.calls[0].limit != 20 || f.calls[0].offset != 0 {
		t.Errorf("status = %d, calls = %+v, want 200 and limit 20, offset 0", rec.Code, f.calls)
	}
}

// An account without repository is an empty array, which a client reads as
// "none", where null would be an error of its own.
func TestAnAccountWithoutRepositoryAnswersAnEmptyArray(t *testing.T) {
	t.Parallel()
	_, bob := bobWithGitHub(t, &fakeLister{})
	rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) || !strings.Contains(rec.Body.String(), `"total":0`) {
		t.Errorf("status = %d; body %s; want 200, \"items\":[] and \"total\":0", rec.Code, rec.Body)
	}
}

func TestAPageOutOfItsRangeIsRefusedWithoutCallingGitHub(t *testing.T) {
	t.Parallel()
	f := &fakeLister{}
	_, bob := bobWithGitHub(t, f)
	for _, query := range []string{"?limit=0", "?limit=101", "?limit=-1", "?offset=-1", "?limit=x", "?offset=1.5"} {
		rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath+query, "", nil)
		if code, _ := problemOf(t, rec.Body.String()); rec.Code != http.StatusBadRequest || code != "request.invalid_parameter" {
			t.Errorf("%s: status = %d, code = %s; want 400 request.invalid_parameter", query, rec.Code, code)
		}
	}
	for _, query := range []string{"?limit=1", "?limit=100", "?offset=0", "?offset=1000000"} {
		if rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath+query, "", nil); rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", query, rec.Code)
		}
	}
	if n := f.count(); n != 4 {
		t.Errorf("GitHub was called %d times, want 4: once for each valid request only", n)
	}
}

func TestWithoutASessionNothingIsListed(t *testing.T) {
	t.Parallel()
	f := &fakeLister{}
	s := serveRepositories(t, f)
	s.As("bob")
	s.Connect("bob", "github")
	rec := apitest.Send(t, s.Handler(), http.MethodGet, repositoriesPath, "", nil)
	if rec.Code != http.StatusUnauthorized || f.count() != 0 {
		t.Errorf("status = %d after %d calls, want 401 and none", rec.Code, f.count())
	}
}

func TestAUserWithoutAWorkingConnectionToGitHubIsAskedToConnect(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(s *apitest.WorkflowsServer){
		"never connected":                  func(*apitest.WorkflowsServer) {},
		"connected to another service":     func(s *apitest.WorkflowsServer) { s.Connect("bob", "gmail") },
		"another user connected to github": func(s *apitest.WorkflowsServer) { s.As("eve"); s.Connect("eve", "github") },
		"a broken connection": func(s *apitest.WorkflowsServer) {
			s.Connect("bob", "github")
			s.Break("bob", "connection.refresh_refused")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := &fakeLister{page: connectors.RepositoryPage{Total: 1, Items: []connectors.Repository{{FullName: "a/b", ID: 1, InstallationID: 1}}}}
			s := serveRepositories(t, f)
			bob := s.As("bob")
			prepare(s)
			rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath, "", nil)
			if code, _ := problemOf(t, rec.Body.String()); rec.Code != http.StatusConflict || code != "connection.required" {
				t.Errorf("status = %d, code = %s; want 409 connection.required; body %s", rec.Code, code, rec.Body)
			}
			if f.count() != 0 {
				t.Errorf("GitHub was called %d times, want none", f.count())
			}
		})
	}
}

// What the user sees of a token GitHub refuses: the connection is Not working,
// and no later request calls GitHub with that token again.
func TestATokenGitHubRefusesBreaksTheConnection(t *testing.T) {
	t.Parallel()
	f := &fakeLister{err: errors.Join(node.ErrTokenRefused, errors.New("github answered 401"))}
	s, bob := bobWithGitHub(t, f)
	s.Connect("bob", "gmail")

	rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath, "", nil)
	if code, _ := problemOf(t, rec.Body.String()); rec.Code != http.StatusConflict || code != "connection.required" {
		t.Fatalf("status = %d, code = %s; want 409 connection.required; body %s", rec.Code, code, rec.Body)
	}
	got := list(t, bob)
	if len(got) != 2 || got[0].Service != "github" || got[0].Status != "broken" || got[0].Reason == nil || *got[0].Reason != "connection.token_refused" {
		t.Errorf("connections = %+v, want github broken because of connection.token_refused", got)
	}
	if got[1].Service != "gmail" || got[1].Status != "connected" {
		t.Errorf("gmail = %+v, want it untouched", got[1])
	}
	apitest.Send(t, bob, http.MethodGet, repositoriesPath, "", nil)
	if f.count() != 1 {
		t.Errorf("GitHub was called %d times, want 1: the broken connection is not used again", f.count())
	}
}

// Only a refusal of the token breaks a connection: GitHub being down, or slow,
// says nothing of it.
func TestAFailureOfGitHubAnswers502AndBreaksNothing(t *testing.T) {
	t.Parallel()
	f := &fakeLister{err: errors.New("github answered 502 (access_token=" + apitest.AccessToken + ")")}
	_, bob := bobWithGitHub(t, f)
	rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath, "", nil)
	code, detail := problemOf(t, rec.Body.String())
	if rec.Code != http.StatusBadGateway || code != "service.unavailable" {
		t.Errorf("status = %d, code = %s; want 502 service.unavailable; body %s", rec.Code, code, rec.Body)
	}
	if strings.Contains(detail, "502") || strings.Contains(rec.Body.String(), apitest.AccessToken) {
		t.Errorf("body %s tells what GitHub answered", rec.Body)
	}
	if got := list(t, bob); len(got) != 1 || got[0].Status != "connected" {
		t.Errorf("connections = %+v, want github still connected", got)
	}
}

func TestAListingOverItsBudgetAnswers502(t *testing.T) {
	connectionroutes.SetListBudget(t, 100*time.Millisecond)
	f := &fakeLister{wait: func(ctx context.Context) { <-ctx.Done() }, err: context.DeadlineExceeded}
	_, bob := bobWithGitHub(t, f)
	start := time.Now()
	rec := apitest.Send(t, bob, http.MethodGet, repositoriesPath, "", nil)
	if rec.Code != http.StatusBadGateway || time.Since(start) > 5*time.Second {
		t.Errorf("status = %d after %s, want 502 within the budget", rec.Code, time.Since(start))
	}
}
