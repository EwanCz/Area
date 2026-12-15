// Package revocation sends the requests that revoke a token at its provider.
package revocation

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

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
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return httpclient.Explain(req.Context(), client, err)
	}
	_ = res.Body.Close()
	if !slices.Contains(want, res.StatusCode) {
		return fmt.Errorf("the provider answered %d, want %v", res.StatusCode, want)
	}
	return nil
}
