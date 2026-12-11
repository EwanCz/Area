// Command worker will take jobs from the queue and run the workflows. For now
// it connects to the database, then waits to be stopped.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/database"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.OpenMigrated(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}

	// A broken node type stops the start-up rather than a user's run.
	registry, err := connectors.Registry()
	if err != nil {
		slog.Error("node registry", "err", err)
		os.Exit(1)
	}

	_ = newEngine(db, registry, os.Getenv) // the jobs of the queue will run it

	slog.Info("worker started")
	<-ctx.Done()
	slog.Info("worker stopped")
}
