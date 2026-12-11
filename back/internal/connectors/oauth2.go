package connectors

import (
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"
)

// OAuth2Configs returns the OAuth2 client of each service whose app is
// configured, by service id. getenv reads the configuration, os.Getenv outside
// tests.
func OAuth2Configs(getenv func(string) string) map[string]*oauth2.Config {
	configs := map[string]*oauth2.Config{}
	add := func(service, prefix string, endpoint oauth2.Endpoint) {
		id, secret := getenv(prefix+"_CLIENT_ID"), getenv(prefix+"_CLIENT_SECRET")
		if id == "" || secret == "" {
			return
		}
		// Otherwise the library tries two styles, and sends a refused refresh
		// token twice.
		endpoint.AuthStyle = oauth2.AuthStyleInParams
		configs[service] = &oauth2.Config{ClientID: id, ClientSecret: secret, Endpoint: endpoint}
	}
	add("github", "GITHUB", endpoints.GitHub)
	add("gmail", "GMAIL", endpoints.Google)
	return configs
}
