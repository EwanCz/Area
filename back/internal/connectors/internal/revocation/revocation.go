// Package revocation sends the requests that revoke a token at its provider.
package revocation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

// Send sends req with client, the shared client of the process made to follow
// no redirect (httpclient.NoRedirect); the call is bounded by the limits of
// client and by the context of req. It returns an error unless the provider
// answers one of want. The error never holds the address of req, which may
// hold a credential (a Discord webhook's token is part of its path): only
// what went wrong.
func Send(client *http.Client, req *http.Request, want ...int) error {
	res, err := client.Do(req)
	if err != nil {
		return httpclient.Explain(req.Context(), client, httpclient.WithoutAddress(err))
	}
	_ = res.Body.Close()
	if !slices.Contains(want, res.StatusCode) {
		return fmt.Errorf("the provider answered %d, want %v", res.StatusCode, want)
	}
	return nil
}

// BasicAuth is the id and the secret of the application the product registered
// at a provider, which some providers ask for to revoke a token.
type BasicAuth struct{ ID, Secret string }

// FormToken revokes a token of c by posting it as a form to endpoint, the
// revocation of RFC 7009 that Google and Discord offer, and returns an error
// unless the provider answers want. It sends the refresh token of c, which
// ends its access token too, and the access token only when c has no refresh
// token. auth, when not nil, is sent as the basic authentication of the
// request; client is the shared client of the process, made to follow no
// redirect (see Send). The error holds neither a token, nor the secret of the
// app, nor the endpoint.
func FormToken(ctx context.Context, client *http.Client, endpoint string, c connections.Connection, auth *BasicAuth, want int) error {
	token := c.AccessToken // may have expired, unlike the refresh token
	if c.RefreshToken != nil {
		token = *c.RefreshToken
	}
	form := url.Values{"token": {token}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form))
	if err != nil {
		// Go's error holds the endpoint, which a caller may build from a credential.
		return errors.New("revoking the token: the request cannot be built")
	}
	if auth != nil {
		req.SetBasicAuth(auth.ID, auth.Secret)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return Send(client, req, want)
}
