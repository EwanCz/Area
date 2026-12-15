package github

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
)

// recorded serves a as fakeListings does, and records the requests it gets as
// "path?query", in order.
func recorded(t *testing.T, a account) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.RequestURI())
		mu.Unlock()
		listings(a)(w, r)
	})
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

// list asks for limit repositories from offset, as the user of testToken.
func list(t *testing.T, srv *httptest.Server, limit, offset int) (RepositoryPage, error) {
	t.Helper()
	return Lister{baseURL: srv.URL}.List(t.Context(), commentInput(srv, nil), limit, offset)
}

// names is the full name of each repository of page.
func names(page RepositoryPage) []string {
	out := make([]string, len(page.Items))
	for i, r := range page.Items {
		out[i] = r.FullName
	}
	return out
}

// want is the full names owner/repo-from to owner/repo-(to-1).
func want(owner string, from, to int) []string {
	var out []string
	for i := from; i < to; i++ {
		out = append(out, fmt.Sprintf("%s/repo-%d", owner, i))
	}
	return out
}

func TestListOfAnAccountWithoutInstallationIsEmpty(t *testing.T) {
	srv, requests := recorded(t, account{})
	page, err := list(t, srv, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 || page.Total != 0 {
		t.Errorf("page = %+v, want no item (not nil) and a total of 0", page)
	}
	if got := requests(); len(got) != 1 {
		t.Errorf("requests = %v, want the listing of the installations only", got)
	}
}

func TestListOfAnInstallationWithoutRepositoryIsEmpty(t *testing.T) {
	srv, _ := recorded(t, account{{id: 7, login: "octo-org"}})
	page, err := list(t, srv, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 || page.Total != 0 {
		t.Errorf("page = %+v, want an empty page", page)
	}
}

func TestListGivesTheNameAndTheIdsOfEachRepository(t *testing.T) {
	srv, _ := recorded(t, account{
		{id: 7, login: "octo-org", repos: []listedRepository{{ID: 71, FullName: "octo-org/hello"}, {ID: 72, FullName: "octo-org/world"}}},
		{id: 8, login: "octocat", repos: []listedRepository{{ID: 81, FullName: "octocat/dotfiles"}}},
	})
	page, err := list(t, srv, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	wanted := []Repository{
		{FullName: "octo-org/hello", ID: 71, InstallationID: 7},
		{FullName: "octo-org/world", ID: 72, InstallationID: 7},
		{FullName: "octocat/dotfiles", ID: 81, InstallationID: 8},
	}
	if !slices.Equal(page.Items, wanted) || page.Total != 3 {
		t.Errorf("page = %+v, want %+v and a total of 3", page, wanted)
	}
}

// The boundaries of a page of 100, the page size of GitHub's listings: exactly
// one page, one more, and the windows around them.
func TestListPagesTheRepositoriesOfOneInstallation(t *testing.T) {
	for _, tt := range []struct {
		name          string
		repos         int
		limit, offset int
		from, to      int // the repositories wanted, repo-<from> to repo-<to-1>
	}{
		{"fewer than a page", 3, 20, 0, 0, 3},
		{"exactly one page of GitHub", 100, 100, 0, 0, 100},
		{"one more than a page, the first page", 101, 100, 0, 0, 100},
		{"one more than a page, the last one", 101, 100, 100, 100, 101},
		{"several pages, the first", 250, 100, 0, 0, 100},
		{"several pages, the second", 250, 100, 100, 100, 200},
		{"several pages, the last", 250, 100, 200, 200, 250},
		{"a window over two pages of GitHub", 250, 100, 50, 50, 150},
		{"a small window over the edge of two pages", 250, 20, 90, 90, 110},
		{"a small window inside the second page", 250, 20, 130, 130, 150},
		{"the last repository", 250, 100, 249, 249, 250},
		{"the offset is the total", 250, 100, 250, 0, 0},
		{"the offset is past the end", 250, 100, 300, 0, 0},
		{"a page of one", 250, 1, 100, 100, 101},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := recorded(t, account{{id: 7, login: "o", repos: repos("o", 1000, tt.repos)}})
			page, err := list(t, srv, tt.limit, tt.offset)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(page); !slices.Equal(got, want("o", tt.from, tt.to)) {
				t.Errorf("repositories = %v, want repo-%d to repo-%d", got, tt.from, tt.to-1)
			}
			if page.Total != tt.repos {
				t.Errorf("total = %d, want %d: it counts every page", page.Total, tt.repos)
			}
		})
	}
}

func TestListContinuesInTheNextInstallation(t *testing.T) {
	a := account{
		{id: 1, login: "a", repos: repos("a", 100, 3)},
		{id: 2, login: "b", repos: repos("b", 200, 0)},
		{id: 3, login: "c", repos: repos("c", 300, 4)},
	}
	for _, tt := range []struct {
		name          string
		limit, offset int
		wanted        []string
	}{
		{"the window crosses an installation without repository", 2, 2, []string{"a/repo-2", "c/repo-0"}},
		{"the window starts in the second installation", 3, 3, want("c", 0, 3)},
		{"the window is inside the last one", 2, 5, want("c", 2, 4)},
		{"the window is the whole account", 100, 0, append(want("a", 0, 3), want("c", 0, 4)...)},
		{"past the end", 5, 7, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := recorded(t, a)
			page, err := list(t, srv, tt.limit, tt.offset)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(page); !slices.Equal(got, tt.wanted) || page.Total != 7 {
				t.Errorf("page = %v of %d, want %v of 7", got, page.Total, tt.wanted)
			}
		})
	}
}

// What an installation outside the window costs, and what the window costs
// inside one: the bound of the calls, as GitHub's rate limit counts them.
func TestListReadsOnlyThePagesOfTheWindow(t *testing.T) {
	srv, requests := recorded(t, account{
		{id: 1, login: "a", repos: repos("a", 1000, 250)},
		{id: 2, login: "b", repos: repos("b", 2000, 250)},
		{id: 3, login: "c", repos: repos("c", 3000, 250)},
	})
	// 270 to 290: the second installation, in its first page.
	page, err := list(t, srv, 20, 270)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(page); !slices.Equal(got, want("b", 20, 40)) || page.Total != 750 {
		t.Errorf("page = %v of %d, want b/repo-20 to b/repo-39 of 750", got, page.Total)
	}
	wanted := []string{
		"/user/installations?per_page=100",
		"/user/installations/1/repositories?per_page=100&page=3", // before the window: its count only, from a page past the offset
		"/user/installations/2/repositories?per_page=100&page=1",
		"/user/installations/3/repositories?per_page=1&page=1", // after the window: its count only
	}
	if got := requests(); !slices.Equal(got, wanted) {
		t.Errorf("requests = %v, want %v", got, wanted)
	}
}

// Each installation costs a call: only the first page of installations is read.
func TestListReadsTheFirstHundredInstallationsAtMost(t *testing.T) {
	var a account
	for i := range 101 {
		a = append(a, fakeInstallation{id: int64(i + 1), login: fmt.Sprintf("o%d", i), repos: repos(fmt.Sprintf("o%d", i), int64(1000*(i+1)), 1)})
	}
	srv, requests := recorded(t, a)
	page, err := list(t, srv, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 100 || page.Total != 100 {
		t.Errorf("page = %d items of %d, want 100 of 100: the 101st installation is not read", len(page.Items), page.Total)
	}
	if got := requests(); len(got) != 1+100 {
		t.Errorf("%d requests, want 101", len(got))
	}
}

func TestListSkipsAnInstallationGoneBetweenTheListings(t *testing.T) {
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/user/installations":
			writeJSON(w, map[string]any{"total_count": 2, "installations": []map[string]any{{"id": 3, "account": map[string]any{"login": "a"}}, {"id": 4, "account": map[string]any{"login": "b"}}}})
		case strings.HasPrefix(r.URL.Path, "/user/installations/3/"):
			w.WriteHeader(http.StatusNotFound)
		default:
			writeJSON(w, map[string]any{"total_count": 1, "repositories": []map[string]any{{"id": 41, "full_name": "b/hello"}}})
		}
	})
	page, err := list(t, srv, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(page); !slices.Equal(got, []string{"b/hello"}) || page.Total != 1 {
		t.Errorf("page = %v of %d, want b/hello of 1", got, page.Total)
	}
}

// Only a 401 says the token is refused: a 403 is a missing permission or the
// rate limit, and breaking the connection for it would ask the user to connect
// again for nothing.
func TestListSaysATokenGitHubRefusesIsRefused(t *testing.T) {
	for status, refused := range map[int]bool{
		http.StatusUnauthorized: true, http.StatusForbidden: false, http.StatusTooManyRequests: false, http.StatusBadGateway: false,
	} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
			_, err := list(t, srv, 20, 0)
			var answer *APIError
			if !errors.As(err, &answer) || answer.Status != status {
				t.Fatalf("error = %v, want the APIError %d", err, status)
			}
			if got := errors.Is(err, node.ErrTokenRefused); got != refused {
				t.Errorf("wraps ErrTokenRefused = %v, want %v", got, refused)
			}
		})
	}
}

// The second listing too: the token may be revoked between the two calls.
func TestListSaysATokenRefusedByTheSecondListingIsRefused(t *testing.T) {
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/installations" {
			writeJSON(w, map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 3, "account": map[string]any{"login": "a"}}}})
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
	if _, err := list(t, srv, 20, 0); !errors.Is(err, node.ErrTokenRefused) {
		t.Errorf("error = %v, want ErrTokenRefused", err)
	}
}

func TestListRefusesAnAnswerThatIsNotTheListing(t *testing.T) {
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`<html>`)) })
	if _, err := list(t, srv, 20, 0); err == nil || errors.Is(err, node.ErrTokenRefused) {
		t.Errorf("error = %v, want a failure that is not a refusal of the token", err)
	}
}

func TestListSendsTheTokenAsABearer(t *testing.T) {
	var seen []string
	var mu sync.Mutex
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		listings(account{{id: 7, login: "o", repos: repos("o", 1, 1)}})(w, r)
	})
	if _, err := list(t, srv, 20, 0); err != nil {
		t.Fatal(err)
	}
	for _, header := range seen {
		if header != "Bearer "+testToken {
			t.Errorf("Authorization = %q, want the token of the user as a bearer", header)
		}
	}
	if len(seen) != 2 {
		t.Errorf("%d requests, want 2", len(seen))
	}
}
