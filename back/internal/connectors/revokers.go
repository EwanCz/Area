package connectors

import (
	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/github"
	"github.com/EwanCz/Area/back/internal/connectors/internal/gmail"
)

// Revokers returns the revoker of each service whose provider offers
// revocation, by service id. getenv reads the configuration, os.Getenv outside
// tests. GitHub gets none without the id and the secret of its app, which its
// revocation asks for.
func Revokers(getenv func(string) string) map[string]connections.Revoker {
	revokers := map[string]connections.Revoker{"gmail": gmail.NewRevoker()}
	if id, secret := getenv("GITHUB_CLIENT_ID"), getenv("GITHUB_CLIENT_SECRET"); id != "" && secret != "" {
		revokers["github"] = github.NewRevoker(id, secret)
	}
	return revokers
}
