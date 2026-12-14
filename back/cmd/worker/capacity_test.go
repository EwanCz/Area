package main

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/runs"
)

// settle is how long the tests below watch the runs held by the gate for one
// more to start. It only widens the window in which a worker running too many
// jobs shows itself; the counts, not the clock, decide the test.
const settle = 300 * time.Millisecond

// gate is a reaction that holds its run until release is closed, and counts
// how many runs it holds at once.
type gate struct {
	nodetest.Fake
	calls, running, peak atomic.Int32
	entered              chan struct{} // one value per call, when it starts
	release              chan struct{}
	once                 sync.Once
}

// open lets every held run go; a test that fails calls it through defer, so
// the stop of the client does not wait for the runs.
func (g *gate) open() { g.once.Do(func() { close(g.release) }) }

func newGate() *gate {
	return &gate{Fake: nodetest.Reaction("gate"), entered: make(chan struct{}, 1000), release: make(chan struct{})}
}

func (g *gate) Execute(ctx context.Context, _ node.Input) (node.Values, error) {
	g.calls.Add(1)
	n := g.running.Add(1)
	defer g.running.Add(-1)
	for p := g.peak.Load(); n > p && !g.peak.CompareAndSwap(p, n); p = g.peak.Load() {
	}
	g.entered <- struct{}{}
	select {
	case <-g.release:
		return node.Values{"id": "x"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// waitEntered returns once n calls started.
func (g *gate) waitEntered(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-g.entered:
		case <-time.After(10 * time.Second):
			t.Fatalf("%d of %d runs started", i, n)
		}
	}
}

// gated is a fixture whose worker executes runs of the gate reaction.
func gated(t *testing.T, queued int) (fixture, *gate) {
	t.Helper()
	f := newFixture(t)
	g := newGate()
	w, err := newWorker(f.db, slog.Default(), g)
	if err != nil {
		t.Fatal(err)
	}
	f.worker = w
	for i := 0; i < queued; i++ {
		f.queue(t, "fake.gate")
	}
	return f, g
}

func TestTheConcurrencyBoundsTheRunsExecutedAtOnceAndReachesIt(t *testing.T) {
	for _, c := range []int{1, 2, maxConcurrency} {
		t.Run("concurrency "+strconv.Itoa(c), func(t *testing.T) {
			queued := 2*c + 1
			f, g := gated(t, queued)
			ended := f.startWith(t, c)
			defer g.open()

			g.waitEntered(t, c)
			time.Sleep(settle)
			if got := g.running.Load(); got != int32(c) {
				t.Fatalf("%d runs held at once with %d queued, want exactly %d", got, queued, c)
			}

			g.open()
			waitFor(t, ended, queued)
			if peak, calls := g.peak.Load(), g.calls.Load(); peak != int32(c) || calls != int32(queued) {
				t.Fatalf("peak of %d runs at once, %d calls; want %d and %d", peak, calls, c, queued)
			}
		})
	}
}

func TestRunsQueuedForThreeWorkersAreEachExecutedOnce(t *testing.T) {
	const clients, perClient, queued = 3, 2, 12
	f, g := gated(t, queued)
	defer g.open()
	merged := make(chan *river.Event, queued)
	for i := 0; i < clients; i++ {
		ended := f.startWith(t, perClient)
		go func() {
			for {
				select {
				case e := <-ended:
					merged <- e
				case <-t.Context().Done():
					return
				}
			}
		}()
	}

	// Every client holds its two runs: one client alone cannot hold six.
	g.waitEntered(t, clients*perClient)
	time.Sleep(settle)
	if got := g.running.Load(); got != clients*perClient {
		t.Fatalf("%d runs held at once, want %d: %d clients of %d", got, clients*perClient, clients, perClient)
	}

	g.open()
	waitFor(t, merged, queued)
	if calls := g.calls.Load(); calls != queued {
		t.Fatalf("the reaction was called %d times for %d runs, want once each", calls, queued)
	}
	if n := dbtest.Count(t, f.db, "SELECT count(*) FROM runs WHERE status = ?", runs.StatusSucceeded); n != queued {
		t.Errorf("%d runs succeeded, want %d", n, queued)
	}
	// Each job went to one client, at its first attempt.
	if n := dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'run-workflow' AND state = 'completed' AND attempt = 1 AND cardinality(attempted_by) = 1"); n != queued {
		t.Errorf("%d jobs completed by one client at their first attempt, want %d", n, queued)
	}
	if n := dbtest.Count(t, f.db, "SELECT count(DISTINCT attempted_by[1]) FROM river_job WHERE kind = 'run-workflow'"); n != clients {
		t.Errorf("jobs taken by %d clients, want %d", n, clients)
	}
}
