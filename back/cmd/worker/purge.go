package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/events"
)

const (
	// defaultRetention is how long an event is kept when EVENT_RETENTION is
	// not set: 30 days, provisional (ADR 0003).
	defaultRetention = 30 * 24 * time.Hour
	// minRetention is the shortest EVENT_RETENTION accepted. The stored event
	// is what recognises a delivery arriving again, and GitHub redelivers a
	// delivery of the past 3 days: an event purged before that would start
	// its workflows a second time.
	minRetention = 3 * 24 * time.Hour
	// purgeEvery is how often the events past their retention are deleted.
	purgeEvery = time.Hour
)

// readRetention reads EVENT_RETENTION with getenv, as a Go duration ("720h"):
// how long a stored event is kept. An unset or empty variable takes
// defaultRetention; anything that is not a duration of at least minRetention
// (72h, accepted) is refused.
func readRetention(getenv func(string) string) (time.Duration, error) {
	text := getenv("EVENT_RETENTION")
	if text == "" {
		return defaultRetention, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil {
		return 0, fmt.Errorf("EVENT_RETENTION: %w", err)
	}
	if d < minRetention {
		return 0, fmt.Errorf("EVENT_RETENTION: %s is shorter than %s, the time GitHub may redeliver a delivery", text, minRetention)
	}
	return d, nil
}

// purgeWorker works the purge-events job: it deletes the events received
// longer ago than the retention. The runs they started stay, so the history
// remains readable.
type purgeWorker struct {
	river.WorkerDefaults[events.PurgeArgs]
	events    *events.Store
	retention time.Duration
	now       func() time.Time
	logger    *slog.Logger
}

// Work returns an error when the purge stopped on one: the batches already
// deleted stay deleted, and the next period carries on.
func (w *purgeWorker) Work(ctx context.Context, job *river.Job[events.PurgeArgs]) error {
	cutoff := w.now().Add(-w.retention)
	n, err := w.events.DeleteBefore(ctx, cutoff)
	if err != nil {
		return fmt.Errorf("purging the events received before %s (%d deleted): %w", cutoff.Format(time.RFC3339), n, err)
	}
	w.logger.Info("old events purged", "job_id", job.ID, "deleted", n, "before", cutoff)
	return nil
}

// purgeJob is the job the queue inserts every purgeEvery, from the first start
// of a worker too. River inserts it from the one worker it elects leader, so
// several workers purge once, not once each.
func purgeJob() *river.PeriodicJob {
	return river.NewPeriodicJob(
		river.PeriodicInterval(purgeEvery),
		func() (river.JobArgs, *river.InsertOpts) { return events.PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true},
	)
}
