package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/EwanCz/Area/back/internal/node"
)

// maxInstallations bounds the installations Lister reads: one page of GitHub's
// largest size, since each one costs a call of its own.
const maxInstallations = pageSize

// Repository is a repository the user sees through an installation of the
// GitHub App.
type Repository struct {
	FullName       string // owner/name, as GitHub spells it
	ID             int64
	InstallationID int64
}

// RepositoryPage is a window of the repositories of a user, and how many there
// are in all.
type RepositoryPage struct {
	Items []Repository // never nil
	Total int
}

// Lister lists the repositories a user reaches through the installations of
// the GitHub App, for the builder to offer them.
type Lister struct {
	baseURL string // of the GitHub API; empty means defaultAPI, tests set a fake
}

// NewLister returns a Lister that calls GitHub.
func NewLister() Lister { return Lister{} }

// List returns the limit repositories from the offset-th of those the user of
// in reaches: the installations GET /user/installations answers (the first
// maxInstallations), each with its repositories, GET
// /user/installations/{id}/repositories, in the order GitHub gives them.
//
// GitHub pages by number, so the window is read from the pages of pageSize
// that hold it, at most two for the installation where it starts; an
// installation before or after the window costs one call, for its count. It
// makes at most 1 + maxInstallations + 1 calls, never retried.
//
// An answer of GitHub other than a 200 is returned as an *APIError; a 401,
// which says the token itself is refused, also wraps node.ErrTokenRefused. An
// installation that disappears between the two listings counts for none.
func (l Lister) List(ctx context.Context, in node.Input, limit, offset int) (RepositoryPage, error) {
	var installations struct {
		Installations []listedInstallation `json:"installations"`
	}
	if err := get(ctx, in, l.baseURL, fmt.Sprintf("/user/installations?per_page=%d", maxInstallations), &installations); err != nil {
		return RepositoryPage{}, listError(err)
	}
	page := RepositoryPage{Items: []Repository{}}
	skip := offset // what of the window's start is still ahead
	for _, installation := range installations.Installations {
		if installation.ID <= 0 {
			continue
		}
		repos, count, err := l.window(ctx, in, installation.ID, skip, limit-len(page.Items))
		if err != nil {
			return RepositoryPage{}, listError(err)
		}
		for _, r := range repos {
			page.Items = append(page.Items, Repository{FullName: r.FullName, ID: r.ID, InstallationID: installation.ID})
		}
		page.Total += count
		skip = max(0, skip-count)
	}
	return page, nil
}

// window reads the repositories of installation id from the from-th, n at most
// (none when n is 0), and how many the installation holds.
func (l Lister) window(ctx context.Context, in node.Input, id int64, from, n int) ([]listedRepository, int, error) {
	path := "/user/installations/" + strconv.FormatInt(id, 10) + "/repositories"
	read := func(perPage, number int) (repos []listedRepository, count int, err error) {
		var answer struct {
			Total        int                `json:"total_count"`
			Repositories []listedRepository `json:"repositories"`
		}
		err = get(ctx, in, l.baseURL, fmt.Sprintf("%s?per_page=%d&page=%d", path, perPage, number), &answer)
		var refused *APIError
		if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
			return nil, 0, nil // removed since it was listed
		}
		return answer.Repositories, answer.Total, err
	}
	if n == 0 {
		_, count, err := read(1, 1)
		return nil, count, err
	}
	first := from/pageSize + 1
	repos, count, err := read(pageSize, first)
	if err != nil {
		return nil, 0, err
	}
	start := from - (first-1)*pageSize // in the page just read
	if start >= len(repos) {
		return nil, count, nil
	}
	found := slices.Clone(repos[start:min(len(repos), start+n)])
	if start+n > pageSize && first*pageSize < count { // the window goes on in the next page
		more, _, err := read(pageSize, first+1)
		if err != nil {
			return nil, 0, err
		}
		found = append(found, more[:min(len(more), start+n-pageSize)]...)
	}
	return found, count, nil
}

// listError says what failed, and wraps node.ErrTokenRefused when GitHub
// refused the token.
func listError(err error) error {
	var answer *APIError
	if errors.As(err, &answer) && answer.Status == http.StatusUnauthorized {
		return fmt.Errorf("github: listing the repositories: %w: %w", node.ErrTokenRefused, err)
	}
	return fmt.Errorf("github: listing the repositories: %w", err)
}
