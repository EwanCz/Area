package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/runs"
)

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestARunCutByTheStopIsLeftForTheNextAttemptWhichResumesIt(t *testing.T) {
	f := newFixture(t)
	id := f.queue(t, "fake.stopping", "fake.ok")
	ctx, cancel := context.WithCancel(t.Context())
	f.stopping.during = cancel // the soft stop ends while node_1 runs; node_1 still ends

	err := f.worker.Work(ctx, job(runs.ExecuteArgs{RunID: id}))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Work = %v, want the cancel: the job must come back", err)
	}
	r := f.run(t, id)
	if r.Status != runs.StatusRunning || r.Error != nil || len(r.Steps) != 2 || r.Steps[1].ID != "node_1" {
		t.Fatalf("run %s, error %v, steps %d; want running with the trigger and node_1 recorded", r.Status, r.Error, len(r.Steps))
	}
	if f.ok.calls.Load() != 0 {
		t.Fatalf("node_2 called %d times after the stop, want 0", f.ok.calls.Load())
	}

	// The next attempt, after the restart.
	if err := f.worker.Work(t.Context(), job(runs.ExecuteArgs{RunID: id})); err != nil {
		t.Fatal(err)
	}
	r = f.run(t, id)
	if r.Status != runs.StatusSucceeded || len(r.Steps) != 3 {
		t.Fatalf("run %s with %d steps, want succeeded with 3", r.Status, len(r.Steps))
	}
	if f.stopping.calls.Load() != 1 || f.ok.calls.Load() != 1 {
		t.Fatalf("node_1 called %d times, node_2 %d; want 1 and 1", f.stopping.calls.Load(), f.ok.calls.Load())
	}
}

func TestANodeCutByTheStopIsNotRecordedFailedAndRunsAgain(t *testing.T) {
	f := newFixture(t)
	id := f.queue(t, "fake.stopping", "fake.ok")
	ctx, cancel := context.WithCancel(t.Context())
	f.stopping.during, f.stopping.cut = cancel, true // node_1's call is cut by the stop

	if err := f.worker.Work(ctx, job(runs.ExecuteArgs{RunID: id})); !errors.Is(err, context.Canceled) {
		t.Fatalf("Work = %v, want the cancel", err)
	}
	r := f.run(t, id)
	if r.Status != runs.StatusRunning || len(r.Steps) != 1 {
		t.Fatalf("run %s with steps %d; want running with the trigger alone: node_1 was cut, not failed", r.Status, len(r.Steps))
	}

	if err := f.worker.Work(t.Context(), job(runs.ExecuteArgs{RunID: id})); err != nil {
		t.Fatal(err)
	}
	// node_1 runs again: it may have acted before the cut (ADR 0003's open case).
	if r := f.run(t, id); r.Status != runs.StatusSucceeded || f.stopping.calls.Load() != 2 || f.ok.calls.Load() != 1 {
		t.Fatalf("run %s, node_1 called %d times, node_2 %d; want succeeded, 2, 1", r.Status, f.stopping.calls.Load(), f.ok.calls.Load())
	}
}

func TestARunPastTheJobTimeoutIsRecordedFailed(t *testing.T) {
	f := newFixture(t)
	id := f.queue(t, "fake.stopping", "fake.ok")
	// River's JobTimeout is a deadline; it passes while node_1 runs.
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	f.stopping.during = func() { <-ctx.Done() }

	if err := f.worker.Work(ctx, job(runs.ExecuteArgs{RunID: id})); err != nil {
		t.Fatalf("Work = %v, want the run recorded and its job completed", err)
	}
	if r := f.run(t, id); r.Status != runs.StatusFailed || r.Error == nil || *r.Error != `before step "node_2": context deadline exceeded` {
		t.Fatalf("run %s, error %v", r.Status, deref(r.Error))
	}
	if f.ok.calls.Load() != 0 {
		t.Fatalf("node_2 called %d times after the timeout, want 0", f.ok.calls.Load())
	}
}

func TestEveryRunQueuedWhileTheWorkerWasStoppedRunsOnceItStarts(t *testing.T) {
	f := newFixture(t)
	ids := []uuid.UUID{f.queue(t, "fake.ok"), f.queue(t, "fake.ok"), f.queue(t, "fake.ok")}
	ended := f.start(t)

	for _, e := range waitFor(t, ended, len(ids)) {
		if e.Kind != river.EventKindJobCompleted || e.Job.Attempt != 1 {
			t.Errorf("job %d ended as %s at attempt %d", e.Job.ID, e.Kind, e.Job.Attempt)
		}
	}
	for _, id := range ids {
		if r := f.run(t, id); r.Status != runs.StatusSucceeded {
			t.Errorf("run %s: %s, want succeeded", id, r.Status)
		}
	}
	if n := f.ok.calls.Load(); n != int32(len(ids)) {
		t.Fatalf("reaction called %d times, want %d: once per run", n, len(ids))
	}
}
