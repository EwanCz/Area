package discord

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/connectors/internal/revocation"
)

// Revoker ends what a user allowed at Discord: the webhook, then the tokens of
// the authorization.
type Revoker struct {
	clientID, clientSecret string
	baseURL                string // of the Discord API; tests replace it
	client                 *http.Client
}

// revoker is how the product revokes what a user allowed at Discord, which
// asks for the id and the secret of the app.
var revoker = &provider.Revoker{
	NeedsApp: true,
	New: func(id, secret string, client *http.Client) connections.Revoker {
		return NewRevoker(id, secret, client)
	},
}

// NewRevoker returns the Revoker of the app clientID, which calls Discord with
// client, the shared client of the process, made to follow no redirect.
func NewRevoker(clientID, clientSecret string, client *http.Client) *Revoker {
	return &Revoker{clientID: clientID, clientSecret: clientSecret, baseURL: defaultAPI, client: client}
}

// Revoke deletes the webhook of c, then revokes its tokens, which Discord
// ends together. The second runs even when the first failed: a webhook that
// cannot be deleted must not keep the tokens alive, and the other way round.
func (r *Revoker) Revoke(ctx context.Context, c connections.Connection) error {
	return errors.Join(r.Discard(ctx, c), r.revokeTokens(ctx, c))
}

// Discard deletes the webhook of c at Discord. A webhook Discord does not know
// any more is deleted already.
func (r *Revoker) Discard(ctx context.Context, c connections.Connection) error {
	if c.Webhook == nil {
		return nil // nothing was created
	}
	w, err := readWebhook(*c.Webhook)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, w.address(r.baseURL), nil)
	if err != nil {
		return errors.New("deleting the webhook: the request cannot be built")
	}
	// Its address holds the token of the webhook, which Send keeps out of its errors.
	if err := revocation.Send(r.client, req, http.StatusNoContent, http.StatusNotFound); err != nil {
		return fmt.Errorf("deleting the webhook: %w", err)
	}
	return nil
}

// revokeTokens revokes the tokens of c; Discord ends every token of the
// authorization either way, and asks for the app's id and secret.
func (r *Revoker) revokeTokens(ctx context.Context, c connections.Connection) error {
	auth := &revocation.BasicAuth{ID: r.clientID, Secret: r.clientSecret}
	return revocation.FormToken(ctx, r.client, r.baseURL+"/oauth2/token/revoke", c, auth, http.StatusOK)
}
