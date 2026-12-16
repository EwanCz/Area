// Package connections connects the session's user to services, lists and
// disconnects them.
package connections

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/node"
)

// revokeTimeout bounds how long a disconnection waits for the provider; it is
// shorter than the 10 s requests in flight get when the API stops.
const revokeTimeout = 5 * time.Second

// listBudget bounds the whole listing of the repositories of a user: their
// token, refreshed if need be, and every call to GitHub. A variable so that a
// test does not wait for it.
var listBudget = 20 * time.Second

// githubService is the id of the service whose repositories ListGithubRepositories lists.
const githubService = "github"

// RepositoryLister lists the repositories of a user at GitHub, as connectors.GitHubRepositories does.
type RepositoryLister interface {
	List(ctx context.Context, in node.Input, limit, offset int) (connectors.RepositoryPage, error)
}

// Handler implements the operations on connections.
type Handler struct {
	Store      *connections.Store
	Authorizer *connections.Authorizer
	ReturnURL  string                         // of the services screen, which a connection ends on
	Revokers   map[string]connections.Revoker // by service id
	// Tokens gives the access token of the user for GitHub, and hears it refused.
	Tokens       *connections.Tokens
	Repositories RepositoryLister
	// HTTP is the shared client of every call to a third party.
	HTTP *http.Client
}

func (h Handler) ListConnections(ctx context.Context, _ api.ListConnectionsRequestObject) (api.ListConnectionsResponseObject, error) {
	list, err := h.Store.List(ctx, session.Caller(ctx).ID)
	if err != nil {
		return nil, err
	}
	items := make([]api.Connection, len(list))
	for i, c := range list {
		items[i] = connectionBody(c)
	}
	return api.ListConnections200JSONResponse{Items: items}, nil
}

// ListGithubRepositories answers 409 without calling GitHub when the user has
// no working connection to it, and when GitHub refuses the token, which it also
// marks as broken: the user connects again. Any other failure of GitHub is a
// 502, logged, and breaks nothing.
func (h Handler) ListGithubRepositories(ctx context.Context, req api.ListGithubRepositoriesRequestObject) (api.ListGithubRepositoriesResponseObject, error) {
	limit, offset, err := routes.Page(req.Params.Limit, req.Params.Offset)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, listBudget)
	defer cancel()
	caller := session.Caller(ctx).ID
	token, err := h.Tokens.Token(ctx, caller, githubService)
	if errors.Is(err, connections.ErrBlocked) {
		return nil, connectionRequired()
	}
	if err != nil {
		return nil, err
	}
	in := node.Input{HTTP: h.HTTP, Token: func(context.Context) (string, error) { return token, nil }}
	page, err := h.Repositories.List(ctx, in, limit, offset)
	switch {
	case errors.Is(err, node.ErrTokenRefused):
		if err := h.Tokens.Refused(ctx, caller, githubService, token); err != nil {
			return nil, err
		}
		return nil, connectionRequired()
	case err != nil:
		slog.WarnContext(ctx, "listing the repositories of github", "user", caller, "err", err)
		return nil, problem.New(http.StatusBadGateway, api.CodeServiceUnavailable, "GitHub did not answer; try again later.")
	}
	items := make([]api.GithubRepository, len(page.Items))
	for i, r := range page.Items {
		items[i] = api.GithubRepository{FullName: r.FullName, RepositoryId: r.ID, InstallationId: r.InstallationID}
	}
	return api.ListGithubRepositories200JSONResponse{Items: items, Total: page.Total}, nil
}

func connectionRequired() error {
	return problem.New(http.StatusConflict, api.CodeConnectionRequired, "Connect GitHub (again): its repositories are read with your connection.")
}

func (h Handler) StartConnection(ctx context.Context, req api.StartConnectionRequestObject) (api.StartConnectionResponseObject, error) {
	address, err := h.Authorizer.Start(ctx, session.Caller(ctx).ID, req.Body.Service)
	if errors.Is(err, connections.ErrNotConnectable) {
		return nil, serviceUnknown(http.StatusUnprocessableEntity)
	}
	if err != nil {
		return nil, err
	}
	return api.StartConnection202JSONResponse{AuthorizationUrl: address}, nil
}

// FinishConnection sends the browser back to the services screen with the
// result. The caller may have no session: their state is then refused, since
// nobody without an id started a connection.
func (h Handler) FinishConnection(ctx context.Context, req api.FinishConnectionRequestObject) (api.FinishConnectionResponseObject, error) {
	if !h.Authorizer.Connectable(req.Service) {
		return nil, serviceUnknown(http.StatusNotFound)
	}
	back, err := url.Parse(h.ReturnURL)
	if err != nil {
		return nil, err
	}
	caller := session.Caller(ctx).ID
	replaced, err := h.Authorizer.Finish(ctx, caller, req.Service, connections.Callback{
		State: text(req.Params.State), Code: text(req.Params.Code), Error: text(req.Params.Error),
	})
	query := url.Values{"service": {req.Service}}
	if replaced != nil {
		h.discard(ctx, *replaced) // the new connection is saved: nothing the old one held is used any more
	}
	if err != nil {
		query.Set("error", resultCode(err))
		slog.WarnContext(ctx, "service not connected", "service", req.Service, "user", caller, "err", err)
	}
	back.RawQuery = query.Encode()
	return api.FinishConnection303Response{Headers: api.FinishConnection303ResponseHeaders{Location: back.String()}}, nil
}

// resultCode is what the services screen is told of err, a code of the
// Location header in openapi.yaml.
func resultCode(err error) string {
	switch {
	case errors.Is(err, connections.ErrStateInvalid):
		return "connection.state_invalid"
	case errors.Is(err, connections.ErrConsentRefused):
		return "connection.consent_refused"
	case errors.Is(err, connections.ErrScopesMissing):
		return "connection.scopes_missing"
	default:
		return "connection.failed"
	}
}

func serviceUnknown(status int) error {
	return problem.New(status, api.CodeConnectionServiceUnknown, "This server connects no service with this id.")
}

// text is s, or "" when s is nil.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// DeleteConnection deletes the tokens first, then revokes them: whatever the
// provider answers, the product can no longer use them.
func (h Handler) DeleteConnection(ctx context.Context, req api.DeleteConnectionRequestObject) (api.DeleteConnectionResponseObject, error) {
	// Some text that names no service, such as "%00", would be refused by
	// PostgreSQL and answer 500.
	if !node.ValidServiceID(req.Service) {
		return api.DeleteConnection204Response{}, nil
	}
	gone, err := h.Store.Delete(ctx, session.Caller(ctx).ID, req.Service)
	if err != nil {
		return nil, err
	}
	if gone != nil {
		h.revoke(ctx, *gone)
	}
	return api.DeleteConnection204Response{}, nil
}

// revoke ends c at its provider, even if the client has gone: nothing else
// holds its tokens any more. A failure is only logged.
func (h Handler) revoke(ctx context.Context, c connections.Connection) {
	revoker, ok := h.Revokers[c.Service]
	if !ok {
		slog.InfoContext(ctx, "token not revoked: no revocation is configured", "service", c.Service, "user", c.UserID)
		return
	}
	h.call(ctx, c, "token not revoked", revoker.Revoke)
}

// discard frees at the provider of c what c left there, once a new connection
// to the same service replaced it. Only a revoker that can do it without
// ending the grant of the new connection is asked to. A failure is only
// logged.
func (h Handler) discard(ctx context.Context, c connections.Connection) {
	if discarder, ok := h.Revokers[c.Service].(connections.Discarder); ok {
		h.call(ctx, c, "replaced connection not discarded", discarder.Discard)
	}
}

// call runs end for c with a time limit, and logs failure when it fails. The
// client having gone does not stop it.
func (h Handler) call(ctx context.Context, c connections.Connection, failure string, end func(context.Context, connections.Connection) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), revokeTimeout)
	defer cancel()
	if err := end(ctx, c); err != nil {
		slog.WarnContext(ctx, failure, "service", c.Service, "user", c.UserID, "err", err)
	}
}

// connectionBody is c as the API shows it: without its tokens.
func connectionBody(c connections.Connection) api.Connection {
	status := api.Connected
	if c.BrokenReason != nil {
		status = api.Broken
	}
	return api.Connection{Service: c.Service, Status: status, Reason: c.BrokenReason, ConnectedAt: c.CreatedAt}
}
