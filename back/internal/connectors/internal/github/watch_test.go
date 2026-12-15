package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

// account is what GitHub knows of the user of testToken: the installations
// of the App the user can reach, each with the repositories the user can see
// through it.
type account []fakeInstallation

type fakeInstallation struct {
	id    int64
	login string
	repos []listedRepository
}

// repos returns n repositories of owner named repo-0 to repo-<n-1>, with ids
// from first.
func repos(owner string, first int64, n int) []listedRepository {
	list := make([]listedRepository, n)
	for i := range list {
		list[i] = listedRepository{ID: first + int64(i), FullName: fmt.Sprintf("%s/repo-%d", owner, i)}
	}
	return list
}

// fakeListings serves GitHub's two listings for a as GitHub documents them:
// only to the bearer of testToken (401 otherwise), paged by per_page (30 by
// default, 100 at most) and page, with total_count and members Watch does not
// read; an installation the user cannot reach answers 404.
func fakeListings(t *testing.T, a account) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	return fakeGitHub(t, listings(a))
}

// listings is the handler of fakeListings.
func listings(a account) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-GitHub-Api-Version") != apiVersion {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
			return
		}
		perPage, page := query(r, "per_page", 30), query(r, "page", 1)
		perPage = min(perPage, 100)
		window := func(n int) (int, int) {
			from := min((page-1)*perPage, n)
			return from, min(from+perPage, n)
		}
		if r.URL.Path == "/user/installations" {
			from, to := window(len(a))
			var items []map[string]any
			for _, i := range a[from:to] {
				items = append(items, map[string]any{
					"id": i.id, "app_id": 1, "target_type": "Organization",
					"account": map[string]any{"login": i.login, "id": i.id * 7, "type": "Organization"},
				})
			}
			writeJSON(w, map[string]any{"total_count": len(a), "installations": items})
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, "/user/installations/")
		id, found := strings.CutSuffix(rest, "/repositories")
		if !ok || !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		for _, i := range a {
			if strconv.FormatInt(i.id, 10) != id {
				continue
			}
			from, to := window(len(i.repos))
			var items []map[string]any
			for _, repo := range i.repos[from:to] {
				items = append(items, map[string]any{
					"id": repo.ID, "full_name": repo.FullName, "private": true, "node_id": "R_x",
					"permissions": map[string]bool{"pull": true},
				})
			}
			writeJSON(w, map[string]any{"total_count": len(i.repos), "repository_selection": "selected", "repositories": items})
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}
}

func query(r *http.Request, name string, otherwise int) int {
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || n < 1 {
		return otherwise
	}
	return n
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// watch runs Watch for repository against srv.
func watch(t *testing.T, srv *httptest.Server, repository string) (node.Watch, error) {
	t.Helper()
	return PullRequestOpened{baseURL: srv.URL}.Watch(t.Context(), commentInput(srv, node.Values{"repository": repository}))
}

// refusal fails t unless err is the refusal of Watch, on the parameter
// repository, and returns its text.
func refusal(t *testing.T, err error) string {
	t.Helper()
	var field node.FieldError
	if !errors.Is(err, node.ErrNotWatchable) || !errors.As(err, &field) || field.Param != "repository" {
		t.Fatalf("error = %v, want ErrNotWatchable on the parameter repository", err)
	}
	return err.Error()
}

func TestWatchFindsTheRepositoryAmongThoseTheUserSees(t *testing.T) {
	a := account{
		{id: 11, login: "someone", repos: repos("someone", 100, 3)},
		{id: 12, login: "Octo-Org", repos: repos("Octo-Org", 5000, 150)},
	}
	srv, requests := fakeListings(t, a)
	// The 121st repository is on the second page; the owner and the name are
	// typed in another case than GitHub's.
	got, err := watch(t, srv, "octo-org/REPO-120")
	if err != nil {
		t.Fatal(err)
	}
	if want := (node.Watch{Subscription: "12", Resource: "5120"}); got != want {
		t.Errorf("Watch = %+v, want %+v", got, want)
	}
	if n := requests.Load(); n != 3 { // one page of installations, two of repositories
		t.Errorf("%d requests, want 3", n)
	}
}

// The App not installed on the owner, and a repository the user cannot see
// or the installation was not given, answer the same: a different answer would
// tell eve that bob's private repository exists.
func TestWatchAnswersTheSameWhenTheAppIsMissingOrTheRepositoryHidden(t *testing.T) {
	eve := account{{id: 21, login: "eve", repos: repos("eve", 1, 2)}, {id: 22, login: "team", repos: repos("team", 50, 2)}}
	srv, _ := fakeListings(t, eve)
	cases := map[string]string{
		"bob's private repository": "bob/secret",
		"no installation on owner": "nobody/repo-0",
		"a repository not given":   "team/repo-7",
		"another owner's name":     "eve/repo-0x",
	}
	var answers []string
	for name, repository := range cases {
		_, err := watch(t, srv, repository)
		text := refusal(t, err)
		if strings.Contains(text, repository) {
			t.Errorf("%s: the refusal %q repeats the repository", name, text)
		}
		answers = append(answers, text)
	}
	for _, a := range answers[1:] {
		if a != answers[0] {
			t.Errorf("refusals differ: %q and %q", answers[0], a)
		}
	}
}

func TestWatchOfAnEmptyAccountCallsOnceForEachListing(t *testing.T) {
	cases := map[string]struct {
		account  account
		requests int32
	}{
		"no installation":            {account{}, 1},
		"an installation, no repo":   {account{{id: 1, login: "a", repos: nil}}, 2},
		"exactly one page, all seen": {account{{id: 1, login: "a", repos: repos("a", 1, 100)}}, 3},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv, requests := fakeListings(t, c.account)
			_, err := watch(t, srv, "a/missing")
			refusal(t, err)
			if n := requests.Load(); n != c.requests {
				t.Errorf("%d requests, want %d", n, c.requests)
			}
		})
	}
}

// Each listing is read at most maxPages pages of pageSize: 1,000 items.
func TestWatchReadsTenPagesOfEachListingAtMost(t *testing.T) {
	many := account{{id: 1, login: "a", repos: repos("a", 1, 1001)}}
	cases := map[string]struct {
		account    account
		repository string
		found      bool
		requests   int32
	}{
		"the 100th repository":           {many, "a/repo-99", true, 2},
		"the 101st repository":           {many, "a/repo-100", true, 3},
		"the 1,000th repository":         {many, "a/repo-999", true, 11},
		"the 1,001st repository":         {many, "a/repo-1000", false, 11},
		"the 1,001st installation":       {installations(1001), "owner-1000/repo-0", false, 10},
		"the 1,000th installation":       {installations(1001), "owner-999/repo-0", true, 11},
		"none among exactly 1,000 repos": {account{{id: 1, login: "a", repos: repos("a", 1, 1000)}}, "a/zzz", false, 11},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv, requests := fakeListings(t, c.account)
			_, err := watch(t, srv, c.repository)
			if c.found && err != nil {
				t.Fatalf("error = %v, want the repository", err)
			}
			if !c.found {
				refusal(t, err)
			}
			if n := requests.Load(); n != c.requests {
				t.Errorf("%d requests, want %d", n, c.requests)
			}
		})
	}
}

// installations returns n installations on the owners owner-0 to
// owner-<n-1>, each with one repository repo-0.
func installations(n int) account {
	a := make(account, n)
	for i := range a {
		owner := fmt.Sprintf("owner-%d", i)
		a[i] = fakeInstallation{id: int64(i + 1), login: owner, repos: repos(owner, int64(i+1)*10, 1)}
	}
	return a
}

// lookups are the calls that read GitHub's listings with the user's token:
// Watch, when a workflow is enabled, Recheck, on each event, and List, when the
// builder offers the repositories. All answer the errors of GitHub, of the
// token and of a slow call the same way.
var lookups = map[string]func(context.Context, *httptest.Server, node.Input) error{
	"Watch": func(ctx context.Context, srv *httptest.Server, in node.Input) error {
		_, err := PullRequestOpened{baseURL: srv.URL}.Watch(ctx, in)
		return err
	},
	"Recheck": func(ctx context.Context, srv *httptest.Server, in node.Input) error {
		return PullRequestOpened{baseURL: srv.URL}.Recheck(ctx, in, node.Watch{Subscription: "1", Resource: "1"})
	},
	"List": func(ctx context.Context, srv *httptest.Server, in node.Input) error {
		_, err := Lister{baseURL: srv.URL}.List(ctx, in, 20, 0)
		return err
	},
}

// An error of GitHub is not a refusal: GitHub could not tell, so the user may
// watch the repository, or the worker check it again, once GitHub answers.
func TestLookupsReturnTheErrorsOfGitHub(t *testing.T) {
	cases := map[string]struct {
		status      int
		header      string
		rateLimited bool
	}{
		"token refused":  {http.StatusUnauthorized, "", false},
		"forbidden":      {http.StatusForbidden, "", false},
		"rate limited":   {http.StatusForbidden, "X-RateLimit-Remaining", true},
		"too many":       {http.StatusTooManyRequests, "", true},
		"server failure": {http.StatusBadGateway, "", false},
	}
	for op, lookup := range lookups {
		for name, c := range cases {
			t.Run(op+"/"+name, func(t *testing.T) {
				srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
					if c.header != "" {
						w.Header().Set(c.header, "0")
					}
					w.WriteHeader(c.status)
				})
				err := lookup(t.Context(), srv, commentInput(srv, node.Values{"repository": "a/b"}))
				var answer *APIError
				if errors.Is(err, node.ErrNotWatchable) || !errors.As(err, &answer) || answer.Status != c.status || answer.RateLimited != c.rateLimited {
					t.Fatalf("error = %v, want an APIError %d, rate limited %v", err, c.status, c.rateLimited)
				}
			})
		}
	}
}

func TestLookupsSendTheTokenOfTheUser(t *testing.T) {
	for op, lookup := range lookups {
		t.Run(op, func(t *testing.T) {
			srv, _ := fakeListings(t, account{{id: 1, login: "a", repos: repos("a", 1, 1)}})
			in := commentInput(srv, node.Values{"repository": "a/repo-0"})
			in.Token = func(context.Context) (string, error) { return "ghu_another", nil }
			var answer *APIError
			if err := lookup(t.Context(), srv, in); !errors.As(err, &answer) || answer.Status != http.StatusUnauthorized {
				t.Fatalf("error = %v, want the 401 of a token GitHub does not know", err)
			}
		})
	}
}

func TestLookupsCallNobodyWithoutAToken(t *testing.T) {
	for op, lookup := range lookups {
		t.Run(op, func(t *testing.T) {
			blocked := errors.New("the connection is broken")
			srv, requests := fakeListings(t, account{})
			in := commentInput(srv, node.Values{"repository": "a/b"})
			in.Token = func(context.Context) (string, error) { return "", blocked }
			if err := lookup(t.Context(), srv, in); !errors.Is(err, blocked) || errors.Is(err, node.ErrNotWatchable) {
				t.Fatalf("error = %v, want the error of the token", err)
			}
			if n := requests.Load(); n != 0 {
				t.Errorf("%d requests, want none", n)
			}
		})
	}
}

func TestLookupsGiveUpAfterTheRequestLimitOfTheSharedClient(t *testing.T) {
	for op, lookup := range lookups {
		t.Run(op, func(t *testing.T) {
			release := make(chan struct{})
			srv, _ := fakeGitHub(t, func(http.ResponseWriter, *http.Request) { <-release })
			t.Cleanup(func() { close(release) })
			start := time.Now()
			in := commentInput(srv, node.Values{"repository": "a/b"})
			in.HTTP = nodetest.LimitedClient(50 * time.Millisecond)
			err := lookup(t.Context(), srv, in)
			if errors.Is(err, node.ErrNotWatchable) {
				t.Fatalf("error = %v, want a failure, not a refusal", err)
			}
			nodetest.WantNamedLimit(t, err, "github", 50*time.Millisecond, testToken)
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Errorf("gave up after %s, want about 50ms", elapsed)
			}
		})
	}
}

// An installation removed between the two listings answers 404 for its
// repositories: the App is not installed any more.
func TestWatchRefusesAnInstallationGoneBetweenTheListings(t *testing.T) {
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/installations" {
			writeJSON(w, map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 3, "account": map[string]any{"login": "a"}}}})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := watch(t, srv, "a/b")
	refusal(t, err)
}
