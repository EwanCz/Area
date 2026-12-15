package connectors

import (
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"

	"github.com/EwanCz/Area/back/internal/connectors/internal/discord"
	"github.com/EwanCz/Area/back/internal/connectors/internal/gmail"
)

// OAuth2Configs returns the OAuth2 client of each service whose app is
// configured, by service id. One without a redirect URL refreshes tokens but
// connects nobody. getenv reads the configuration, os.Getenv outside tests.
func OAuth2Configs(getenv func(string) string) map[string]*oauth2.Config {
	configs := map[string]*oauth2.Config{}
	add := func(service, prefix string, endpoint oauth2.Endpoint, scopes []string) {
		id, secret := getenv(prefix+"_CLIENT_ID"), getenv(prefix+"_CLIENT_SECRET")
		if id == "" || secret == "" {
			return
		}
		// Otherwise the library tries two styles, and sends a refused refresh
		// token twice.
		endpoint.AuthStyle = oauth2.AuthStyleInParams
		configs[service] = &oauth2.Config{
			ClientID: id, ClientSecret: secret, Endpoint: endpoint, Scopes: scopes,
			RedirectURL: getenv(prefix + "_REDIRECT_URL"),
		}
	}
	// The user picks the channel at Discord, which answers with a webhook.
	add("discord", "DISCORD", oauth2.Endpoint{AuthURL: discord.AuthURL, TokenURL: discord.TokenURL}, discord.Scopes)
	// A GitHub App asks for no scope: its permissions are set at GitHub.
	add("github", "GITHUB", endpoints.GitHub, nil)
	google := endpoints.Google
	// Google issues a refresh token only for offline access, and only at the
	// first consent unless it is asked for again.
	google.AuthURL += "?access_type=offline&prompt=consent"
	add("gmail", "GMAIL", google, gmail.Scopes)
	return configs
}
