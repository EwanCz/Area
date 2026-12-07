// Package queue_test checks what the product relies on from the River job queue
// on our own schema. It needs a real PostgreSQL, named by TEST_DATABASE_URL.
package queue_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/maintest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

const running = "job running"

type jobArgs struct{}

func (jobArgs) Kind() string { return "queue_test" }

// The child process of maintest is a consumer that never finishes its job, so
// that it can be killed in the middle of it.
func TestMain(m *testing.M) { maintest.Run(m, hangingConsumer) }

func hangingConsumer() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	client, err := newClient(pool, river.Config{}, func(context.Context) error {
		fmt.Println(running)
		select {}
	})
	if err != nil {
		panic(err)
	}
	if err := client.Start(ctx); err != nil {
		panic(err)
	}
	select {}
}

// newClient returns a client that runs work for each job of jobArgs.
func newClient(pool *pgxpool.Pool, config river.Config, work func(context.Context) error) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobArgs]) error {
		return work(ctx)
	}))
	config.Workers = workers
	config.Queues = map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 1}}
	return river.NewClient(riverpgxv5.New(pool), &config)
}

// migrate runs the files of back/migrations in order, each in one transaction
// as Atlas does.
func migrate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	files, err := filepath.Glob("../../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migration found (%v)", err)
	}
	for _, file := range files {
		statements, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		err = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), string(statements))
			return err
		})
		if err != nil {
			t.Fatalf("applying %s: %v", file, err)
		}
	}
}

// Takes up to a minute: the new consumer first has to become the leader in place
// of the killed one, which then rescues the job.
func TestAJobWhoseConsumerWasKilledIsRunByTheNextOne(t *testing.T) {
	url := dbtest.NewDatabase(t, dbtest.BaseURL(t))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	migrate(t, pool)

	// This client only inserts: it is never started.
	producer, err := newClient(pool, river.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	inserted, err := producer.Insert(ctx, jobArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	maintest.StartThenKill(t, running, "DATABASE_URL="+url)

	job, err := producer.JobGet(ctx, inserted.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if job.State != rivertype.JobStateRunning {
		t.Fatalf("state after the kill = %s, want running: the consumer was not killed during the job", job.State)
	}

	next, err := newClient(pool, river.Config{
		JobTimeout:           time.Second,
		RescueStuckJobsAfter: time.Second,
	}, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	completed, unsubscribe := next.Subscribe(river.EventKindJobCompleted)
	defer unsubscribe()
	if err := next.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := next.Stop(context.WithoutCancel(ctx)); err != nil {
			t.Errorf("stopping the consumer: %v", err)
		}
	}()

	select {
	case event := <-completed:
		if event.Job.ID != inserted.Job.ID || event.Job.Attempt != 2 {
			t.Fatalf("completed job %d at attempt %d, want job %d at attempt 2",
				event.Job.ID, event.Job.Attempt, inserted.Job.ID)
		}
	case <-ctx.Done():
		t.Fatal("the job of the killed consumer was never run again")
	}
}
