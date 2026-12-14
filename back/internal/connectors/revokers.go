package connectors

import (
	"net/http"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/github"
	"github.com/EwanCz/Area/back/internal/connectors/internal/gmail"
)

// Revokers returns the revoker of each service whose provider offers
// revocation, by service id, each calling its provider with client, the shared
// client of the process. getenv reads the configuration, os.Getenv outside
// tests. GitHub gets none without the id and the secret of its app, which its
// revocation asks for.
func Revokers(getenv func(string) string, client *http.Client) map[string]connections.Revoker {
	revokers := map[string]connections.Revoker{"gmail": gmail.NewRevoker(client)}
	if id, secret := getenv("GITHUB_CLIENT_ID"), getenv("GITHUB_CLIENT_SECRET"); id != "" && secret != "" {
		revokers["github"] = github.NewRevoker(id, secret, client)
	}
	return revokers
}
