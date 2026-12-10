// Package connections lists and disconnects the services the session's user
// connected.
package connections

import (
	"context"
	"log/slog"
	"regexp"
	"time"

	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/connections"
)

// revokeTimeout bounds how long a disconnection waits for the provider; it is
// shorter than the 10 s requests in flight get when the API stops.
const revokeTimeout = 5 * time.Second

// serviceID matches everything the id of a service can be. Some other text,
// such as "%00", would be refused by PostgreSQL and answer 500.
var serviceID = regexp.MustCompile(`^[a-z0-9_]+$`)

// Handler implements the operations on connections.
type Handler struct {
	Store    *connections.Store
	Revokers map[string]connections.Revoker // by service id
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

// DeleteConnection deletes the tokens first, then revokes them: whatever the
// provider answers, the product can no longer use them.
func (h Handler) DeleteConnection(ctx context.Context, req api.DeleteConnectionRequestObject) (api.DeleteConnectionResponseObject, error) {
	if !serviceID.MatchString(req.Service) {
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
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), revokeTimeout)
	defer cancel()
	if err := revoker.Revoke(ctx, c); err != nil {
		slog.WarnContext(ctx, "token not revoked", "service", c.Service, "user", c.UserID, "err", err)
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
