package connectors

import (
	"net/http"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/discord"
	"github.com/EwanCz/Area/back/internal/connectors/internal/github"
	"github.com/EwanCz/Area/back/internal/connectors/internal/gmail"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

// Revokers returns the revoker of each service whose provider offers
// revocation, by service id, each calling its provider with client, the shared
// client of the process, which they follow no redirect with. getenv reads the configuration, os.Getenv outside
// tests. GitHub and Discord get none without the id and the secret of their
// app, which their revocation asks for.
func Revokers(getenv func(string) string, client *http.Client) map[string]connections.Revoker {
	client = httpclient.NoRedirect(client) // a request that holds a token goes to one address
	revokers := map[string]connections.Revoker{"gmail": gmail.NewRevoker(client)}
	if id, secret := getenv("GITHUB_CLIENT_ID"), getenv("GITHUB_CLIENT_SECRET"); id != "" && secret != "" {
		revokers["github"] = github.NewRevoker(id, secret, client)
	}
	if id, secret := getenv("DISCORD_CLIENT_ID"), getenv("DISCORD_CLIENT_SECRET"); id != "" && secret != "" {
		revokers["discord"] = discord.NewRevoker(id, secret, client)
	}
	return revokers
}
