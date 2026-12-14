// Package revocation sends the requests that revoke a token at its provider.
package revocation

import (
	"fmt"
	"net/http"

	"github.com/EwanCz/Area/back/internal/httpclient"
)

// Send sends req with client, the shared client of the process, which follows
// no redirect here; the call is bounded by the limits of client and by the
// context of req. It returns an error unless the provider answers want. The
// error holds the url of req, so a token must be in its body: never in its
// url.
func Send(client *http.Client, req *http.Request, want int) error {
	res, err := httpclient.NoRedirect(client).Do(req)
	if err != nil {
		return httpclient.Explain(req.Context(), client, err)
	}
	_ = res.Body.Close()
	if res.StatusCode != want {
		return fmt.Errorf("the provider answered %d, want %d", res.StatusCode, want)
	}
	return nil
}
