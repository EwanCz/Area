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
	// their context is cancelled; compose.yaml gives the worker 15 s.
	softStop = 10 * time.Second
)

// newQueue returns the River client that takes the jobs of workers from the
// queue in the database at dbURL, and the pool it uses. Only the kinds in
// workers are fetched: the others stay available for a later version of the
// worker. The pool is a pgx one, apart from GORM's, as ADR 0006 has the worker
// consume with riverpgxv5.
func newQueue(ctx context.Context, dbURL string, workers *river.Workers) (*river.Client[pgx.Tx], *pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return nil, nil, fmt.Errorf("opening the queue's pool: %w", err)
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:              map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: maxWorkers}},
		Workers:             workers,
		FetchOnlyKnownKinds: true,
		SoftStopTimeout:     softStop,
		Logger:              slog.Default(),
	})
	if err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("creating the queue client: %w", err)
	}
	return client, pool, nil
}
