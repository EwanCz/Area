package github

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/connectors/internal/revocation"
)

// Revoker revokes the tokens GitHub issued to one GitHub App or OAuth app.
type Revoker struct {
	clientID, clientSecret string
	baseURL                string // of the GitHub API; tests replace it
	client                 *http.Client
}

// revoker is how the product revokes the tokens of GitHub, which asks for the
// id and the secret of the app.
var revoker = &provider.Revoker{
	NeedsApp: true,
	New: func(id, secret string, client *http.Client) connections.Revoker {
		return NewRevoker(id, secret, client)
	},
}

// NewRevoker returns the Revoker of the app clientID, which calls GitHub with
// client, the shared client of the process, made to follow no redirect.
func NewRevoker(clientID, clientSecret string, client *http.Client) *Revoker {
	return &Revoker{clientID: clientID, clientSecret: clientSecret, baseURL: defaultAPI, client: client}
}

// Revoke deletes the access token of c. It does not delete the grant, which
// would end every other token of the user for the app.
func (r *Revoker) Revoke(ctx context.Context, c connections.Connection) error {
	body, err := json.Marshal(map[string]string{"access_token": c.AccessToken})
	if err != nil {
		return err
	}
	endpoint := r.baseURL + "/applications/" + url.PathEscape(r.clientID) + "/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(r.clientID, r.clientSecret)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	return revocation.Send(r.client, req, http.StatusNoContent)
}
