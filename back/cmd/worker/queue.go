package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

const (
	// maxWorkers is how many jobs one worker runs at the same time; #7 reads
	// it from the environment.
	maxWorkers = 4
	// softStop is how long a SIGTERM lets the jobs in flight finish before
	// their context is cancelled; compose.yaml gives the worker 15 s. A run
	// cut then is left for the next attempt, which resumes it.
	softStop = 10 * time.Second

	// defaultJobTimeout bounds one attempt of a job: its context is
	// cancelled after it, and the run is recorded failed.
	defaultJobTimeout = 5 * time.Minute
	// defaultRescueAfter is how long a job stays running before the queue
	// takes it back from a worker that died: longer than defaultJobTimeout,
	// so a job is never taken back while its first attempt can still run.
	defaultRescueAfter = 6 * time.Minute
)

// timeouts are the two durations River needs to bring back the job of a
// worker killed in the middle of it (ADR 0006).
type timeouts struct {
	job         time.Duration // River's JobTimeout
	rescueAfter time.Duration // River's RescueStuckJobsAfter
}

// defaultTimeouts apply when the environment sets neither.
var defaultTimeouts = timeouts{job: defaultJobTimeout, rescueAfter: defaultRescueAfter}

// readTimeouts reads WORKER_JOB_TIMEOUT and WORKER_RESCUE_AFTER with getenv,
// as Go durations ("5m", "90s"); an unset variable takes its default. Each
// must be positive, and WORKER_RESCUE_AFTER longer than WORKER_JOB_TIMEOUT:
// equal is refused.
func readTimeouts(getenv func(string) string) (timeouts, error) {
	t := defaultTimeouts
	for _, v := range []struct {
		name string
		to   *time.Duration
	}{{"WORKER_JOB_TIMEOUT", &t.job}, {"WORKER_RESCUE_AFTER", &t.rescueAfter}} {
		text := getenv(v.name)
		if text == "" {
			continue
		}
		d, err := time.ParseDuration(text)
		if err != nil {
			return timeouts{}, fmt.Errorf("%s: %w", v.name, err)
		}
		if d <= 0 {
			return timeouts{}, fmt.Errorf("%s: %s is not a positive duration", v.name, text)
		}
		*v.to = d
	}
	if t.rescueAfter <= t.job {
		return timeouts{}, fmt.Errorf("WORKER_RESCUE_AFTER (%s) must be longer than WORKER_JOB_TIMEOUT (%s)", t.rescueAfter, t.job)
	}
	return t, nil
}

// newQueue returns the River client that takes the jobs of workers from the
// queue in the database at dbURL, and the pool it uses. Only the kinds in
// workers are fetched: the others stay available for a later version of the
// worker. The pool is a pgx one, apart from GORM's, as ADR 0006 has the worker
// consume with riverpgxv5.
func newQueue(ctx context.Context, dbURL string, workers *river.Workers, t timeouts) (*river.Client[pgx.Tx], *pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return nil, nil, fmt.Errorf("opening the queue's pool: %w", err)
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:               map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: maxWorkers}},
		Workers:              workers,
		FetchOnlyKnownKinds:  true,
		SoftStopTimeout:      softStop,
		JobTimeout:           t.job,
		RescueStuckJobsAfter: t.rescueAfter,
		Logger:               slog.Default(),
	})
	if err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("creating the queue client: %w", err)
	}
	return client, pool, nil
}
