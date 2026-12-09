package connectors

import (
	"github.com/EwanCz/Area/back/internal/connectors/internal/github"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// Receivers returns the webhook receiver of each service that has its secret,
// by service id. getenv reads the configuration, os.Getenv outside tests. A
// service without a secret gets none: its webhooks could not be verified.
func Receivers(getenv func(string) string) map[string]webhook.Receiver {
	receivers := map[string]webhook.Receiver{}
	if secret := getenv("GITHUB_WEBHOOK_SECRET"); secret != "" {
		receivers["github"] = github.NewReceiver(secret)
	}
	return receivers
}
