package main

import (
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
)

// Two overlapping polls, or a provider and a poll, report the same
// occurrences: each is stored once, queued once and starts each workflow that
// watches it once, however many times its job then runs.
func TestOccurrencesReportedTwiceStartEachWorkflowOnce(t *testing.T) {
	f := newFixture(t)
	first := f.watcher(t, f.user, "fake.trig", nil, "42")
	second := f.watcher(t, f.user, "fake.trig", nil, "42")
	ids := []string{"a", "b", "c"}

	var wg sync.WaitGroup
	start := make(chan struct{})
	for poll := range 2 { // two polls that read the same three occurrences, in opposite orders
		wg.Go(func() {
			<-start
			var list []*events.Event
			for i := range ids {
				id := ids[i]
				if poll == 1 {
					id = ids[len(ids)-1-i]
				}
				list = append(list, &events.Event{Service: "fake", Subscription: "inst-2", Resource: "42", ProviderID: id, Type: "fake.trig", Data: node.Values{}})
			}
			// SaveAll is what a poll calls to store what it found.
			if _, err := f.process.events.SaveAll(t.Context(), list, nil); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()

	if rows, jobs := dbtest.Count(t, f.db, "SELECT count(*) FROM events"), dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'process-event'"); rows != 3 || jobs != 3 {
		t.Fatalf("events = %d, process-event jobs = %d, want 3 and 3", rows, jobs)
	}
	var stored []uuid.UUID
	if err := f.db.Raw("SELECT id FROM events").Scan(&stored).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 { // the job of each event runs twice, as after a crash
		for _, id := range stored {
			f.processed(t, id)
		}
	}

	for _, w := range []string{first.ID.String(), second.ID.String()} {
		if n := dbtest.Count(t, f.db, "SELECT count(*) FROM runs WHERE workflow_id = ?", w); n != 3 {
			t.Errorf("runs of workflow %s = %d, want 3, one per occurrence", w, n)
		}
	}
	if n := dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'run-workflow'"); n != 6 {
		t.Errorf("run-workflow jobs = %d, want 6", n)
	}
}
