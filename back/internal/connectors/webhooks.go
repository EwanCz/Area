package connectors

import (
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// Receivers returns the webhook receiver of each service that has its secret,
// by service id. getenv reads the configuration, os.Getenv outside tests. A
// service without a secret gets none: its webhooks could not be verified.
func Receivers(getenv func(string) string) map[string]webhook.Receiver {
	return receiversOf(providers, getenv)
}

// receiversOf is Receivers for the providers of list. A provider with no
// Receiver has no entry.
func receiversOf(list []provider.Provider, getenv func(string) string) map[string]webhook.Receiver {
	env := provider.Env(getenv)
	receivers := map[string]webhook.Receiver{}
	for _, p := range list {
		if p.Receiver == nil || p.OAuth2 == nil {
			continue // no receiver, or no prefix to read its secret from
		}
		if secret, ok := env.WebhookSecret(p.OAuth2.Prefix); ok {
			receivers[p.Service.ID] = p.Receiver(secret)
		}
	}
	return receivers
}
