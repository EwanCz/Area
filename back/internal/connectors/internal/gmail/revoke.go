// Package gmail acts on Gmail for a user.
package gmail

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/EwanCz/Area/back/internal/connections"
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

// Revoke revokes the refresh token of c, which ends its access token too, or
// the access token of a connection that has no refresh token. Google ends
// every token of the user for the same Google project.
func (r *Revoker) Revoke(ctx context.Context, c connections.Connection) error {
	token := c.AccessToken // may have expired, unlike the refresh token
	if c.RefreshToken != nil {
		token = *c.RefreshToken
	}
	form := url.Values{"token": {token}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, strings.NewReader(form))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return revocation.Send(r.client, req, http.StatusOK)
}
