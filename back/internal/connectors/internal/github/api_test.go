package github

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
)

// page reads page number n, of perPage, of the repositories of installation id.
func page(t *testing.T, a account, id int64, perPage, n int) ([]listedRepository, int, error) {
	t.Helper()
	srv, _ := fakeListings(t, a)
	return repositoriesPage(t.Context(), commentInput(srv, nil), srv.URL, id, perPage, n)
}

func TestRepositoriesPageReadsOnePageAndTheTotal(t *testing.T) {
	a := account{{id: 7, login: "o", repos: repos("o", 1, 250)}}
	srv, seen := recorded(t, a)
	got, total, err := repositoriesPage(t.Context(), commentInput(srv, nil), srv.URL, 7, 100, 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := repos("o", 1, 250)[100:200]; !slices.Equal(got, want) || total != 250 {
		t.Errorf("got %d repositories, total %d; want the 100 after the first 100, total 250", len(got), total)
	}
	if want := []string{"/user/installations/7/repositories?per_page=100&page=2"}; !slices.Equal(seen(), want) {
		t.Errorf("requests = %v, want %v", seen(), want)
	}
}

// The first page, the last (short) page and a page past the end of the list:
// each answers its items and the total, never an error.
func TestRepositoriesPageAtTheBoundsOfTheList(t *testing.T) {
	a := account{{id: 7, login: "o", repos: repos("o", 1, 101)}}
	for name, c := range map[string]struct{ perPage, page, items int }{
		"first page":        {100, 1, 100},
		"last page":         {100, 2, 1},
		"past the end":      {100, 3, 0},
		"one item per page": {1, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			got, total, err := page(t, a, 7, c.perPage, c.page)
			if err != nil || len(got) != c.items || total != 101 {
				t.Errorf("got %d repositories, total %d, error %v; want %d, 101, nil", len(got), total, err, c.items)
			}
		})
	}
}

func TestRepositoriesPageOfAnInstallationWithoutRepositoryIsEmpty(t *testing.T) {
	got, total, err := page(t, account{{id: 7, login: "o"}}, 7, 100, 1)
	if err != nil || len(got) != 0 || total != 0 {
		t.Errorf("got %v, total %d, error %v; want none, 0, nil", got, total, err)
	}
}

func TestRepositoriesPageRefusesAnAnswerWithoutItsList(t *testing.T) {
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"total_count": 3})
	})
	_, _, err := repositoriesPage(t.Context(), commentInput(srv, nil), srv.URL, 7, 100, 1)
	if err == nil || !strings.Contains(err.Error(), "github answered a page without its list of repositories") {
		t.Errorf("error = %v, want %q", err, "github answered a page without its list of repositories")
	}
}

// The helper returns the *APIError as it is: each caller decides what a 404
// means.
func TestRepositoriesPageReturnsTheAPIErrorOfGitHub(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusUnauthorized, http.StatusBadGateway} {
		srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		_, _, err := repositoriesPage(t.Context(), commentInput(srv, nil), srv.URL, 7, 100, 1)
		var answer *APIError
		if !errors.As(err, &answer) || answer.Status != status {
			t.Errorf("status %d: error = %v, want an *APIError with it", status, err)
		}
	}
}

func TestRepositoriesPageNeverPutsTheTokenInAnError(t *testing.T) {
	answers := map[string]http.HandlerFunc{
		"not found":     func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
		"not json":      func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`<html>`)) },
		"no list":       func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, map[string]any{}) },
		"list not list": func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, map[string]any{"repositories": 1}) },
	}
	for name, handler := range answers {
		t.Run(name, func(t *testing.T) {
			srv, _ := fakeGitHub(t, handler)
			_, _, err := repositoriesPage(t.Context(), commentInput(srv, nil), srv.URL, 7, 100, 1)
			if err == nil || strings.Contains(err.Error(), testToken) {
				t.Errorf("error = %v, want one without the token", err)
			}
		})
	}
}

func TestRepositoriesPageCallsNobodyWithoutAToken(t *testing.T) {
	srv, requests := fakeGitHub(t, func(http.ResponseWriter, *http.Request) {})
	_, _, err := repositoriesPage(t.Context(), node.Input{HTTP: srv.Client()}, srv.URL, 7, 100, 1)
	if err == nil || requests.Load() != 0 {
		t.Errorf("error = %v after %d requests, want an error and none", err, requests.Load())
	}
}
