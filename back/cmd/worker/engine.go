package main

import (
	"log/slog"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node"
)

// newEngine returns the engine that runs the workflows, with the connections
// of the users stored in db. getenv reads the configuration.
func newEngine(db *gorm.DB, registry *node.Registry, getenv func(string) string) *engine.Engine {
	return &engine.Engine{
		Registry: registry,
		Tokens:   connections.NewTokens(db, connectors.OAuth2Configs(getenv)).Token,
		Ready:    connections.NewStore(db).Ready,
		Logger:   slog.Default(),
	}
}
