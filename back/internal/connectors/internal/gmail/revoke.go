// Package gmail acts on Gmail for a user.
package gmail

import (
	"context"
	"net/http"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/connectors/internal/revocation"
)

// Revoker revokes the tokens Google issued.
type Revoker struct {
	endpoint string // tests replace it
	client   *http.Client
}

// NewRevoker returns a Revoker that calls Google with client, the shared client
// of the process, made to follow no redirect. Google asks for no client secret.
func NewRevoker(client *http.Client) *Revoker {
	return &Revoker{endpoint: "https://oauth2.googleapis.com/revoke", client: client}
}

// revoker is how the product revokes the tokens of Gmail. Google asks for no
// app to revoke a token, so it is built without the id and the secret.
var revoker = &provider.Revoker{New: func(_, _ string, client *http.Client) connections.Revoker { return NewRevoker(client) }}

// Revoke revokes the refresh token of c, which ends its access token too, or
// the access token of a connection that has no refresh token. Google ends
// every token of the user for the same Google project.
func (r *Revoker) Revoke(ctx context.Context, c connections.Connection) error {
	return revocation.FormToken(ctx, r.client, r.endpoint, c, nil, http.StatusOK)
}
