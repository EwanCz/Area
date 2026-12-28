package connectors

import (
	"golang.org/x/oauth2"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
)

// OAuth2Configs returns the OAuth2 client of each service whose app is
// configured, by service id. One without a redirect URL refreshes tokens but
// connects nobody. getenv reads the configuration, os.Getenv outside tests.
func OAuth2Configs(getenv func(string) string) map[string]*oauth2.Config {
	return oauth2Configs(providers, getenv)
}

// oauth2Configs is OAuth2Configs for the providers of list. A provider with no
// OAuth2 client, or without the id or the secret of its app, has no entry.
func oauth2Configs(list []provider.Provider, getenv func(string) string) map[string]*oauth2.Config {
	env := provider.Env(getenv)
	configs := map[string]*oauth2.Config{}
	for _, p := range list {
		o := p.OAuth2
		if o == nil {
			continue
		}
		id, secret, ok := env.App(o.Prefix)
		if !ok {
			continue
		}
		// Otherwise the library tries two styles, and sends a refused refresh
		// token twice.
		endpoint := o.Endpoint
		endpoint.AuthStyle = oauth2.AuthStyleInParams
		configs[p.Service.ID] = &oauth2.Config{
			ClientID: id, ClientSecret: secret, Endpoint: endpoint, Scopes: o.Scopes,
			RedirectURL: env(o.Prefix + "_REDIRECT_URL"),
		}
	}
	return configs
}
