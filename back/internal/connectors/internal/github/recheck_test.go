package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/node"
)

var _ node.Rechecker = PullRequestOpened{}

// recheck runs Recheck of the repository id in the installation inst against
// srv, as the user of testToken.
func recheck(t *testing.T, srv *httptest.Server, inst string, id int64) error {
	t.Helper()
	w := node.Watch{Subscription: inst, Resource: strconv.FormatInt(id, 10)}
	return PullRequestOpened{baseURL: srv.URL}.Recheck(t.Context(), commentInput(srv, node.Values{"repository": "a/old-name"}), w)
}

// The repository is found by its id: renamed since the workflow was enabled,
// it is still watched, whatever the trigger's parameter says.
func TestRecheckFindsARenamedRepositoryByItsID(t *testing.T) {
	srv, requests := fakeListings(t, account{{id: 1, login: "a", repos: []listedRepository{
		{ID: 4, FullName: "a/other"}, {ID: 5, FullName: "a/new-name"}, // 5 was a/old-name
	}}})
	if err := recheck(t, srv, "1", 5); err != nil {
		t.Fatalf("Recheck of a renamed repository = %v, want nil", err)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("%d requests, want 1: the repositories of the event's installation only", n)
	}
}

// A repository the user cannot see any more, an installation the user cannot
// reach and one removed answer the refusal of Watch, so the workflow is
// skipped rather than tried again.
func TestRecheckRefusesARepositoryTheUserNoLongerSees(t *testing.T) {
	srv, _ := fakeListings(t, account{{id: 1, login: "a", repos: repos("a", 1, 3)}})
	cases := map[string]struct {
		inst string
		id   int64
	}{
		"repository not visible any more":    {"1", 99},
		"installation the user cannot reach": {"2", 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			refusal(t, recheck(t, srv, c.inst, c.id))
		})
	}
}

// A subscription that is not an installation id is refused before GitHub is
// called: it would otherwise go into the path of the request.
func TestRecheckRefusesASubscriptionThatIsNoInstallationID(t *testing.T) {
	srv, requests := fakeListings(t, account{{id: 1, login: "a", repos: repos("a", 1, 3)}})
	for _, inst := range []string{"", "0", "-1", "abc", "1/../../user"} {
		t.Run(inst, func(t *testing.T) {
			refusal(t, recheck(t, srv, inst, 1))
		})
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests, want none", n)
	}
}

// The listing is read at most maxPages pages of pageSize: 1,000 repositories.
func TestRecheckReadsTenPagesAtMost(t *testing.T) {
	cases := map[string]struct {
		repos    int
		id       int64
		found    bool
		requests int32
	}{
		"an installation without repositories": {0, 1, false, 1},
		"the 100th repository":                 {1001, 100, true, 1},
		"none among exactly 100":               {100, 5000, false, 2},
		"the 101st repository":                 {1001, 101, true, 2},
		"the 1,000th repository":               {1001, 1000, true, 10},
		"the 1,001st repository":               {1001, 1001, false, 10},
		"none among exactly 1,000":             {1000, 5000, false, 10},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv, requests := fakeListings(t, account{{id: 1, login: "a", repos: repos("a", 1, c.repos)}})
			err := recheck(t, srv, "1", c.id)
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

// An error of GitHub is not a refusal: GitHub could not tell, so the caller
// tries again.
func TestRecheckReturnsTheErrorsOfGitHub(t *testing.T) {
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
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
				if c.header != "" {
					w.Header().Set(c.header, "0")
				}
				w.WriteHeader(c.status)
			})
			err := recheck(t, srv, "1", 1)
			var answer *APIError
			if errors.Is(err, node.ErrNotWatchable) || !errors.As(err, &answer) || answer.Status != c.status || answer.RateLimited != c.rateLimited {
				t.Fatalf("error = %v, want an APIError %d, rate limited %v", err, c.status, c.rateLimited)
			}
		})
	}
}

func TestRecheckReturnsTheErrorOfTheTokenWithoutCallingGitHub(t *testing.T) {
	blocked := errors.New("the connection is broken")
	srv, requests := fakeListings(t, account{})
	in := commentInput(srv, nil)
	in.Token = func(context.Context) (string, error) { return "", blocked }
	err := PullRequestOpened{baseURL: srv.URL}.Recheck(t.Context(), in, node.Watch{Subscription: "1", Resource: "1"})
	if !errors.Is(err, blocked) || errors.Is(err, node.ErrNotWatchable) {
		t.Fatalf("error = %v, want the error of the token", err)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests, want none", n)
	}
}

func TestRecheckGivesUpAfterTheTimeoutOfACall(t *testing.T) {
	old := callTimeout
	callTimeout = 50 * time.Millisecond
	t.Cleanup(func() { callTimeout = old })
	release := make(chan struct{})
	srv, _ := fakeGitHub(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	err := recheck(t, srv, "1", 1)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, node.ErrNotWatchable) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
}
