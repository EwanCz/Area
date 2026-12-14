package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/maintest"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// envCallsDir names the folder where the reactions of the kill test append a
// line per call, so the test counts the calls of both processes.
const envCallsDir = "WORKER_TEST_CALLS_DIR"

// secondStarted is what the child prints when it reaches the second reaction.
const secondStarted = "second reaction started"

// logged is a reaction that appends a line to dir/<its type> at each call.
// With hang, it prints secondStarted and never returns, so the process can be
// killed during it.
type logged struct {
	nodetest.Fake
	dir  string
	hang bool
}

func (l logged) Execute(context.Context, node.Input) (node.Values, error) {
	f, err := os.OpenFile(filepath.Join(l.dir, l.Def.Type), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if _, err := f.WriteString("called\n"); err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if l.hang {
		fmt.Println(secondStarted)
		select {}
	}
	return node.Values{"id": "x"}, nil
}

// killWorker is the worker of the kill test: the real handler and queue
// client, with two reactions that log their calls in dir; the second hangs
// when hang is set.
func killWorker(db *gorm.DB, dir string, hang bool, logger *slog.Logger) (*executeWorker, error) {
	trig := nodetest.Reaction("trig")
	trig.Def.Kind, trig.Def.Detection, trig.Def.Params = node.KindAction, node.DetectionPolling, nil
	reg, err := node.NewRegistry([]node.Service{{ID: "fake", Name: "Fake", Description: "d", Auth: node.AuthNone}}, []node.Node{
		trig, logged{Fake: nodetest.Reaction("ok"), dir: dir}, logged{Fake: nodetest.Reaction("stopping"), dir: dir, hang: hang},
	})
	if err != nil {
		return nil, err
	}
	store, err := runs.NewStore(db)
	if err != nil {
		return nil, err
	}
	return &executeWorker{runs: store, workflows: workflows.NewStore(db), engine: &engine.Engine{Registry: reg}, logger: logger}, nil
}

// killableWorker is the child process: it works the queue with the worker's
// own timeouts until it is killed.
func killableWorker(dir string) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	db, err := database.OpenMigrated(ctx, url)
	if err != nil {
		panic(err)
	}
	w, err := killWorker(db, dir, true, slog.Default())
	if err != nil {
		panic(err)
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, w)
	client, _, err := newQueue(ctx, url, workers, defaultTimeouts)
	if err != nil {
		panic(err)
	}
	if err := client.Start(ctx); err != nil {
		panic(err)
	}
	select {}
}

func calls(t *testing.T, dir, nodeType string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, nodeType))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "called\n")
}

// Takes up to a minute: the next worker first has to become the leader in
// place of the killed one, which then rescues the job.
func TestARunKilledAfterItsFirstReactionResumesWithoutCallingItAgain(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	id := f.queue(t, "fake.ok", "fake.stopping") // node_1 then node_2, which hangs in the child

	maintest.StartThenKill(t, secondStarted, "DATABASE_URL="+f.url, envCallsDir+"="+dir)

	r := f.run(t, id)
	if r.Status != runs.StatusRunning || len(r.Steps) != 2 || r.Steps[1].ID != "node_1" {
		t.Fatalf("after the kill: run %s with %d steps, want running with the trigger and node_1", r.Status, len(r.Steps))
	}
	if a, b := calls(t, dir, "fake.ok"), calls(t, dir, "fake.stopping"); a != 1 || b != 1 {
		t.Fatalf("after the kill: node_1 called %d times, node_2 %d; want 1 and 1", a, b)
	}

	// The next worker: the same handler, node_2 no longer hangs, and short
	// timeouts so it rescues the job without waiting the default 6 minutes.
	w, err := killWorker(f.db, dir, false, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, w)
	client, pool, err := newQueue(t.Context(), f.url, workers, timeouts{job: time.Second, rescueAfter: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	completed, unsubscribe := client.Subscribe(river.EventKindJobCompleted)
	t.Cleanup(unsubscribe)
	if err := client.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Stop(context.Background()) })

	select {
	case e := <-completed:
		if e.Job.Attempt != 2 || e.Job.State != rivertype.JobStateCompleted {
			t.Fatalf("job completed at attempt %d (%s), want attempt 2", e.Job.Attempt, e.Job.State)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("the job of the killed worker was never run again")
	}

	r = f.run(t, id)
	if r.Status != runs.StatusSucceeded || len(r.Steps) != 3 {
		t.Fatalf("run %s with %d steps, want succeeded with 3", r.Status, len(r.Steps))
	}
	// node_1 ended before the kill and is not called again; node_2 was in
	// flight, so it runs again (ADR 0003's open case).
	if a, b := calls(t, dir, "fake.ok"), calls(t, dir, "fake.stopping"); a != 1 || b != 2 {
		t.Fatalf("node_1 called %d times, node_2 %d; want 1 and 2", a, b)
	}
}
