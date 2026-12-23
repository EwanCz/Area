package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
)

const (
	// pageSize is how many items Watch asks for per page: GitHub's largest.
	pageSize = 100
	// maxPages bounds the pages Watch reads of each listing, so an account
	// with many installations or repositories cannot hold a request for long.
	maxPages = 10
)

// errTooManyPages is returned by firstInPages when maxPages pages were read
// without a match and GitHub may hold more.
var errTooManyPages = fmt.Errorf("more than %d to look through", maxPages*pageSize)

// listedInstallation and listedRepository are the members Watch reads of GitHub's
// listings: the rest of each object is skipped by the decoder.
type (
	listedInstallation struct {
		ID      int64 `json:"id"`
		Account struct {
			Login string `json:"login"`
		} `json:"account"`
	}
	listedRepository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	}
)

// Watch finds the repository of the trigger among those the user may see
// through an installation of the GitHub App: the installations the user can
// reach (GET /user/installations), then the repositories of the one installed
// on the owner (GET /user/installations/{id}/repositories). It returns the
// installation id and the repository id, as Parse gives them in an event.
//
// An App not installed on the owner and a repository the user cannot see, or
// that the installation was not given, answer the same error wrapping
// node.ErrNotWatchable: telling them apart would reveal that a private
// repository exists. Any other answer of GitHub is returned as an *APIError.
func (t PullRequestOpened) Watch(ctx context.Context, in node.Input) (node.Watch, error) {
	return watchRepository(ctx, in, t.baseURL)
}

// watchRepository is the Watch of every trigger that reports from one
// repository: baseURL is the GitHub API, empty for the real one.
func watchRepository(ctx context.Context, in node.Input, baseURL string) (node.Watch, error) {
	full, err := repository(in.Params[paramRepository])
	if err != nil {
		return node.Watch{}, notWatchable(err.Error())
	}
	owner, _, _ := strings.Cut(full, "/")
	// GitHub's logins and names are case-insensitive; it answers them in its
	// own case.
	inst, err := firstInPages(ctx, in, baseURL, "/user/installations", "installations",
		func(i listedInstallation) bool { return i.ID > 0 && strings.EqualFold(i.Account.Login, owner) })
	if err != nil {
		return node.Watch{}, watchError(err)
	}
	repo, err := firstInPages(ctx, in, baseURL, "/user/installations/"+strconv.FormatInt(inst.ID, 10)+"/repositories", "repositories",
		func(r listedRepository) bool { return r.ID > 0 && strings.EqualFold(r.FullName, full) })
	if err != nil {
		return node.Watch{}, watchError(err)
	}
	return node.Watch{Subscription: strconv.FormatInt(inst.ID, 10), Resource: strconv.FormatInt(repo.ID, 10)}, nil
}

// Recheck finds the repository w.Resource, by its id, among those the user may
// see through the installation w.Subscription, the one the event came from:
// GET /user/installations/{id}/repositories, maxPages pages at most. Matching
// the id, never the name, keeps a renamed repository; taking the event's
// installation keeps a reinstalled App.
//
// A repository no longer visible, or not given to the installation, an
// installation the user cannot reach or that is gone, and a repository past
// the 1,000th answer the refusal of Watch. Any other answer of GitHub, a
// refused token included, is returned as an *APIError, and an error of the
// token as it is: GitHub could not tell.
func (t PullRequestOpened) Recheck(ctx context.Context, in node.Input, w node.Watch) error {
	return recheckRepository(ctx, in, t.baseURL, w)
}

// recheckRepository is the Recheck of every trigger that reports from one
// repository.
func recheckRepository(ctx context.Context, in node.Input, baseURL string, w node.Watch) error {
	installation, err := strconv.ParseInt(w.Subscription, 10, 64)
	if err != nil || installation <= 0 {
		return notWatchable("the event names no installation of the GitHub App")
	}
	_, err = firstInPages(ctx, in, baseURL, "/user/installations/"+strconv.FormatInt(installation, 10)+"/repositories", "repositories",
		func(r listedRepository) bool { return r.ID > 0 && strconv.FormatInt(r.ID, 10) == w.Resource })
	if err != nil {
		return watchError(err)
	}
	return nil
}

// errNotFound is returned by firstInPages when no item of the listing matches.
var errNotFound = errors.New("not found")

// firstInPages reads path page after page, at most maxPages, and returns the
// first item of the list each page holds under member that match accepts. A
// page shorter than pageSize is the last one.
func firstInPages[T any](ctx context.Context, in node.Input, baseURL, path, member string, match func(T) bool) (T, error) {
	var none T
	for n := 1; n <= maxPages; n++ {
		var page map[string]json.RawMessage
		if err := get(ctx, in, baseURL, fmt.Sprintf("%s?per_page=%d&page=%d", path, pageSize, n), &page); err != nil {
			return none, err
		}
		var list []T
		if err := json.Unmarshal(page[member], &list); err != nil {
			return none, fmt.Errorf("github answered a page without its list of %s: %w", member, err)
		}
		for _, item := range list {
			if match(item) {
				return item, nil
			}
		}
		if len(list) < pageSize {
			return none, errNotFound
		}
	}
	return none, errTooManyPages
}

// watchError turns what firstInPages could not find into the refusal of
// Watch. A 404 on the repositories of an installation (removed since it was
// listed) is not found too.
func watchError(err error) error {
	var answer *APIError
	switch {
	case errors.Is(err, errNotFound), errors.As(err, &answer) && answer.Status == http.StatusNotFound:
		return notWatchable("the GitHub App is not installed on this repository, or you cannot see it")
	case errors.Is(err, errTooManyPages):
		return notWatchable("the GitHub App gives you access to " + err.Error() + ": the repository was not found among them")
	}
	return fmt.Errorf("github: finding the repository to watch: %w", err)
}

func notWatchable(message string) error {
	return fmt.Errorf("%w: %w", node.ErrNotWatchable, node.FieldError{Param: paramRepository, Message: message})
}
