package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/revocation"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

// defaultAPI is the address of Discord's HTTP API.
const defaultAPI = "https://discord.com/api"

// webhook is what the product keeps of the webhook Discord creates with the
// consent: the two values that name it and authorize a call to it.
type webhook struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

// Revoker ends what a user allowed at Discord: the webhook, then the tokens of
// the authorization.
type Revoker struct {
	clientID, clientSecret string
	baseURL                string // of the Discord API; tests replace it
	client                 *http.Client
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
	var w webhook
	if err := json.Unmarshal([]byte(*c.Webhook), &w); err != nil || w.ID == "" || w.Token == "" {
		return errors.New("the stored webhook cannot be read")
	}
	// The token of a webhook is part of its address: the error of the call,
	// which holds the address, is cut down to its cause.
	endpoint := r.baseURL + "/webhooks/" + url.PathEscape(w.ID) + "/" + url.PathEscape(w.Token)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return errors.New("deleting the webhook: the request cannot be built")
	}
	res, err := r.client.Do(req)
	if err != nil {
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return fmt.Errorf("deleting the webhook: %w", httpclient.Explain(ctx, r.client, err))
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusNotFound {
		return fmt.Errorf("deleting the webhook: Discord answered %d", res.StatusCode)
	}
	return nil
}

// revokeTokens revokes the refresh token of c, or its access token when it has
// no refresh token; Discord ends every token of the authorization either way.
func (r *Revoker) revokeTokens(ctx context.Context, c connections.Connection) error {
	token := c.AccessToken // may have expired, unlike the refresh token
	if c.RefreshToken != nil {
		token = *c.RefreshToken
	}
	form := url.Values{"token": {token}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL+"/oauth2/token/revoke", strings.NewReader(form))
	if err != nil {
		return err
	}
	req.SetBasicAuth(r.clientID, r.clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return revocation.Send(r.client, req, http.StatusOK)
}
