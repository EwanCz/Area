// Package revocation sends the requests that revoke a token at its provider.
package revocation

import (
	"fmt"
	"net/http"
)

// client follows no redirect: one would hand the token and the client secret
// to another address.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Send sends req, bounded by its context, and returns an error unless the
// provider answers want. The error holds the url of req, so a token must be in
// its body: never in its url.
func Send(req *http.Request, want int) error {
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode != want {
		return fmt.Errorf("the provider answered %d, want %d", res.StatusCode, want)
	}
	return nil
}
