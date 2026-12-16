package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/envvar"
)

const (
	// defaultConcurrency is how many jobs one worker runs at the same time
	// when WORKER_CONCURRENCY is not set.
	defaultConcurrency = 4
	// maxConcurrency is the most WORKER_CONCURRENCY accepts. A job holds one
	// connection of the database pool at a time (a step's own queries, or
	// the lock of a token refresh), so a worker at the bound opens at most
	// maxConcurrency + queueConns + 1 (the listener) = 43 connections, and
	// two of them with the API fit under PostgreSQL's default of 100. More
	// capacity comes from more workers, or from a PostgreSQL that accepts
	// more connections.
	maxConcurrency = 32
	// queueConns is the size of the queue's own pool: the fetch of jobs, the
	// batch that records their end and the maintenance of the queue. A job
	// holds none of them while it runs, so it does not grow with the
	// concurrency.
	queueConns = 10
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
	var err error
	var t timeouts
	if t.job, err = envvar.Duration(getenv, "WORKER_JOB_TIMEOUT", defaultJobTimeout); err != nil {
		return timeouts{}, err
	}
	if t.rescueAfter, err = envvar.Duration(getenv, "WORKER_RESCUE_AFTER", defaultRescueAfter); err != nil {
		return timeouts{}, err
	}
	if t.rescueAfter <= t.job {
		return timeouts{}, fmt.Errorf("WORKER_RESCUE_AFTER (%s) must be longer than WORKER_JOB_TIMEOUT (%s)", t.rescueAfter, t.job)
	}
	return t, nil
}

// readConcurrency reads WORKER_CONCURRENCY with getenv: how many jobs one
// worker runs at the same time, an integer from 1 to maxConcurrency (both
// accepted); an unset or empty variable takes defaultConcurrency. Anything else,
// 0, a negative number, text, a decimal or a number past the bound, is refused.
func readConcurrency(getenv func(string) string) (int, error) {
	text := getenv("WORKER_CONCURRENCY")
	if text == "" {
		return defaultConcurrency, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("WORKER_CONCURRENCY: %q is not an integer", text)
	}
	if n < 1 || n > maxConcurrency {
		return 0, fmt.Errorf("WORKER_CONCURRENCY: %d is not between 1 and %d", n, maxConcurrency)
	}
	return n, nil
}

// sizeDatabasePool gives the pool of db, which the jobs' handlers share, a
// connection for each of the concurrency jobs running at once, and never fewer
// than database.MaxOpenConns: left at its default, a worker asked to run 32
// jobs would make 22 of them wait for a connection.
func sizeDatabasePool(db *gorm.DB, concurrency int) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("sizing the database pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(max(concurrency, database.MaxOpenConns))
	return nil
}

// newQueue returns the River client that runs concurrency jobs at once, taking
// them from the queue in the database at dbURL, and the pool it uses. Only the
// kinds in workers are fetched: the others stay available for a later version
// of the worker. The pool is a pgx one, apart from GORM's, as ADR 0006 has the
// worker consume with riverpgxv5; it has queueConns connections whatever the
// concurrency. The periodic jobs are inserted by the queue itself, from the
// worker it elects leader.
func newQueue(ctx context.Context, dbURL string, workers *river.Workers, t timeouts, concurrency int, periodic ...*river.PeriodicJob) (*river.Client[pgx.Tx], *pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the queue's database url: %w", err)
	}
	poolConfig.MaxConns = queueConns
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("opening the queue's pool: %w", err)
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:               map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: concurrency}},
		Workers:              workers,
		PeriodicJobs:         periodic,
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
