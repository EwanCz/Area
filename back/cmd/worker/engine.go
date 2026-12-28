package main

import (
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
)

// newEngine returns the engine that runs the workflows, with the connections
// of the users stored in db, and the HTTP client that bounds every call to a
// third party. getenv reads the configuration.
func newEngine(db *gorm.DB, registry *node.Registry, getenv func(string) string) (*engine.Engine, error) {
	client, err := httpclient.FromEnv(getenv)
	if err != nil {
		return nil, err
	}
	cipher, err := connections.NewCipher(getenv("TOKEN_ENCRYPTION_KEY"))
	if err != nil {
		return nil, fmt.Errorf("reading the key of the tokens: %w", err)
	}
	store := connections.NewStore(db, cipher)
	return &engine.Engine{
		Registry: registry,
		Tokens:   connections.NewTokens(store, connectors.OAuth2Configs(getenv), client).Token,
		Webhooks: store.Webhook,
		Break:    store.BreakWebhook,
		HTTP:     client,
		Ready:    store.Ready,
		Logger:   slog.Default(),
	}, nil
}
