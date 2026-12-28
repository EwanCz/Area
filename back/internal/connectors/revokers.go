package connectors

import (
	"net/http"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

// Revokers returns the revoker of each service whose provider offers
// revocation, by service id, each calling its provider with client, the shared
// client of the process, which they follow no redirect with. getenv reads the
// configuration, os.Getenv outside tests. A service whose revocation asks for
// the id and the secret of its app gets none without them; one that asks for
// none always gets one.
func Revokers(getenv func(string) string, client *http.Client) map[string]connections.Revoker {
	return revokersOf(providers, getenv, client)
}

// revokersOf is Revokers for the providers of list. A provider with no
// Revoker has no entry.
func revokersOf(list []provider.Provider, getenv func(string) string, client *http.Client) map[string]connections.Revoker {
	client = httpclient.NoRedirect(client) // a request that holds a token goes to one address
	env := provider.Env(getenv)
	revokers := map[string]connections.Revoker{}
	for _, p := range list {
		r := p.Revoker
		if r == nil {
			continue
		}
		id, secret, ok := "", "", true
		if r.NeedsApp {
			if p.OAuth2 == nil {
				continue // no prefix names its app
			}
			id, secret, ok = env.App(p.OAuth2.Prefix)
		}
		if !ok {
			continue
		}
		revokers[p.Service.ID] = r.New(id, secret, client)
	}
	return revokers
}
