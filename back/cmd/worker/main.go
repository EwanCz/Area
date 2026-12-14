// Command worker takes the run-workflow jobs from the queue and executes their
// runs with the engine, until it is stopped.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	timeouts, err := readTimeouts(os.Getenv)
	if err != nil {
		slog.Error("queue timeouts", "err", err)
		os.Exit(1)
	}

	dbURL := os.Getenv("DATABASE_URL")
	db, err := database.OpenMigrated(ctx, dbURL)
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

	eng, err := newEngine(db, registry, os.Getenv)
	if err != nil {
		slog.Error("engine", "err", err)
		os.Exit(1)
	}
	runStore, err := runs.NewStore(db)
	if err != nil {
		slog.Error("runs", "err", err)
		os.Exit(1)
	}

	workers := river.NewWorkers()
	river.AddWorker(workers, &executeWorker{
		runs: runStore, workflows: workflows.NewStore(db), engine: eng, logger: slog.Default(),
	})
	client, pool, err := newQueue(ctx, dbURL, workers, timeouts)
	if err != nil {
		slog.Error("queue", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Cancelling ctx (SIGTERM) stops the fetching, waits up to softStop for
	// the jobs in flight, then cancels them.
	if err := client.Start(ctx); err != nil {
		slog.Error("queue", "err", err)
		os.Exit(1)
	}
	slog.Info("worker started")
	<-client.Stopped()
	slog.Info("worker stopped")
}
