// Command worker takes the jobs from the queue until it is stopped: it turns
// each stored event into queued runs (process-event), polls the services that
// send no webhook (poll), and executes each run with the engine (run-workflow).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/polls"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/users"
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

	concurrency, err := readConcurrency(os.Getenv)
	if err != nil {
		slog.Error("queue concurrency", "err", err)
		os.Exit(1)
	}

	retention, err := readRetention(os.Getenv)
	if err != nil {
		slog.Error("events retention", "err", err)
		os.Exit(1)
	}

	sender, confirmationURL, err := readMail(os.Getenv)
	if err != nil {
		slog.Error("confirmation emails", "err", err)
		os.Exit(1)
	}
	if sender == nil {
		slog.Warn("SMTP_HOST is not set: no confirmation email is sent, and an account that must be confirmed cannot log in")
	}

	dbURL := os.Getenv("DATABASE_URL")
	db, err := database.OpenMigrated(ctx, dbURL)
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	if err := sizeDatabasePool(db, concurrency); err != nil {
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
	eventStore, err := events.NewStore(db)
	if err != nil {
		slog.Error("events", "err", err)
		os.Exit(1)
	}
	pollStore, err := polls.NewStore(db)
	if err != nil {
		slog.Error("polls", "err", err)
		os.Exit(1)
	}
	workflowStore := workflows.NewStore(db)
	accounts, err := users.NewStore(db)
	if err != nil {
		slog.Error("accounts", "err", err)
		os.Exit(1)
	}

	workers := river.NewWorkers()
	river.AddWorker(workers, &processWorker{
		events: eventStore, workflows: workflowStore, runs: runStore, registry: registry, tokens: eng.Tokens, http: eng.HTTP, logger: slog.Default(),
	})
	river.AddWorker(workers, &pollWorker{
		polls: pollStore, events: eventStore, workflows: workflowStore, registry: registry, tokens: eng.Tokens, http: eng.HTTP, logger: slog.Default(), budget: pollBudget,
	})
	river.AddWorker(workers, &executeWorker{
		runs: runStore, workflows: workflowStore, engine: eng, logger: slog.Default(),
	})
	river.AddWorker(workers, &confirmationWorker{
		accounts: accounts, sender: sender, link: confirmationURL, logger: slog.Default(),
	})
	river.AddWorker(workers, &purgeWorker{
		events: eventStore, retention: retention, now: time.Now, logger: slog.Default(),
	})
	client, pool, err := newQueue(ctx, dbURL, workers, timeouts, concurrency, purgeJob())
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
	slog.Info("worker started", "concurrency", concurrency, "event_retention", retention)
	<-client.Stopped()
	slog.Info("worker stopped")
}
