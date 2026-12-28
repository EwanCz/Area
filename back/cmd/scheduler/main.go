// Command scheduler puts the jobs that come at a time in the queue: today the
// polls of the services that send no webhook, one job per watched key at each
// period (docs/decisions/0011). It only inserts jobs, never works them, and one
// instance of it runs.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/envvar"
	"github.com/EwanCz/Area/back/internal/polls"
)

// defaultPollPeriod is how often each watched key is queued, when POLL_PERIOD
// is not set. **Provisional** (ADR 0011).
const defaultPollPeriod = 60 * time.Second

// minPollPeriod is the shortest POLL_PERIOD accepted: a key polled every 10 s
// costs Gmail 30 units a minute of the 6,000 each user has (ADR 0011), so a
// value below it is a typo ("1s", "1ms") that would flood the queue and the
// quota, not a choice.
const minPollPeriod = 10 * time.Second

// readPollPeriod reads POLL_PERIOD with getenv, as a Go duration ("60s",
// "2m"); unset, it is defaultPollPeriod. It must be at least minPollPeriod.
func readPollPeriod(getenv func(string) string) (time.Duration, error) {
	period, err := envvar.Duration(getenv, "POLL_PERIOD", defaultPollPeriod)
	if err != nil {
		return 0, err
	}
	if period < minPollPeriod {
		return 0, fmt.Errorf("POLL_PERIOD: %v is below the minimum of %v", period, minPollPeriod)
	}
	return period, nil
}

// queuer is what a tick needs of polls.Store.
type queuer interface {
	Due(ctx context.Context) ([]polls.Args, error)
	Queue(ctx context.Context, key polls.Args) error
}

// tick queues the poll of every key that is due. A key whose poll is still
// waiting or running is left alone by the queue (polls.Args.InsertOpts), so a
// slow poll never piles up. It queues the others when one fails, and returns
// how many it queued or found already queued, and the errors joined.
func tick(ctx context.Context, store queuer) (int, error) {
	keys, err := store.Due(ctx)
	if err != nil {
		return 0, err
	}
	var failed []error
	for _, key := range keys {
		if err := store.Queue(ctx, key); err != nil {
			slog.Warn("could not queue a poll", "service", key.Service, "err", err)
			failed = append(failed, err)
		}
	}
	return len(keys) - len(failed), errors.Join(failed...)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	period, err := readPollPeriod(os.Getenv)
	if err != nil {
		slog.Error("scheduler", "err", err)
		os.Exit(1)
	}
	db, err := database.OpenMigrated(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	store, err := polls.NewStore(db)
	if err != nil {
		slog.Error("polls", "err", err)
		os.Exit(1)
	}

	slog.Info("scheduler started", "poll_period", period)
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		if n, err := tick(ctx, store); err != nil {
			slog.Error("queueing the polls", "queued", n, "err", err)
		}
		select {
		case <-ctx.Done():
			slog.Info("scheduler stopped")
			return
		case <-ticker.C:
		}
	}
}
