package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
)

func TestReadRetentionTakesThirtyDaysAndRefusesLessThanTheTimeGitHubRedelivers(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Duration
		refused bool
	}{
		{name: "unset", value: "", want: 30 * 24 * time.Hour},
		{name: "the shortest", value: "72h", want: 72 * time.Hour},
		{name: "one nanosecond short", value: "71h59m59.999999999s", refused: true},
		{name: "a year", value: "8760h", want: 8760 * time.Hour},
		{name: "zero", value: "0s", refused: true},
		{name: "negative", value: "-720h", refused: true},
		{name: "days are not a Go duration", value: "30d", refused: true},
		{name: "a number without unit", value: "720", refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readRetention(func(string) string { return tt.value })
			if tt.refused {
				if err == nil || !strings.HasPrefix(err.Error(), "EVENT_RETENTION") {
					t.Fatalf("readRetention = %v, %v; want an error naming EVENT_RETENTION", got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("readRetention = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

// storedAt stores an event of the fixture received at at, and returns its id.
func (f fixture) storedAt(t *testing.T, providerID string, at time.Time) uuid.UUID {
	t.Helper()
	e := events.Event{Service: "fake", Subscription: "inst-2", Resource: "42", ProviderID: providerID, Type: "fake.trig", Data: node.Values{"title": "kept in the run"}}
	if _, err := f.process.events.Save(t.Context(), &e); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("UPDATE events SET received_at = ? WHERE id = ?", at, e.ID).Error; err != nil {
		t.Fatal(err)
	}
	return e.ID
}

func TestThePurgeDeletesTheEventsPastTheRetentionAndKeepsTheRunsTheyStarted(t *testing.T) {
	f := newFixture(t)
	f.watcher(t, f.user, "fake.trig", nil, "42")
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	const retention = 30 * 24 * time.Hour
	old := f.storedAt(t, "old", now.Add(-retention-time.Second))
	f.storedAt(t, "exactly-at-the-retention", now.Add(-retention))
	f.storedAt(t, "recent", now.Add(-time.Hour))
	f.processed(t, old) // the event started a run before it was purged
	w := &purgeWorker{events: f.process.events, retention: retention, now: func() time.Time { return now }, logger: f.process.logger}

	if err := w.Work(t.Context(), job(events.PurgeArgs{})); err != nil {
		t.Fatalf("Work = %v, want nil", err)
	}

	var left []string
	if err := f.db.Raw("SELECT provider_id FROM events ORDER BY provider_id").Scan(&left).Error; err != nil {
		t.Fatal(err)
	}
	if want := []string{"exactly-at-the-retention", "recent"}; !reflect.DeepEqual(left, want) {
		t.Fatalf("events left = %v, want %v", left, want)
	}
	var r runs.Run
	if err := f.db.Where("event_id IS NULL").Take(&r).Error; err != nil {
		t.Fatalf("the run of the purged event: %v, want it kept with no event", err)
	}
	if r.TriggerData["title"] != "kept in the run" {
		t.Errorf("trigger data of the kept run = %v, want the event's data", r.TriggerData)
	}
}

// A queued process-event job whose event is purged ends without error: the
// worker answers an event that is gone (TestAnEventDeletedBeforeItsJobQueuesNothing).
// The purge itself never touches the queue.
func TestThePurgeLeavesTheJobOfTheEventItDeletes(t *testing.T) {
	f := newFixture(t)
	f.storedAt(t, "old", time.Now().Add(-90*24*time.Hour))
	w := &purgeWorker{events: f.process.events, retention: defaultRetention, now: time.Now, logger: f.process.logger}

	if err := w.Work(t.Context(), job(events.PurgeArgs{})); err != nil {
		t.Fatal(err)
	}

	if jobs := dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'process-event'"); jobs != 1 {
		t.Fatalf("process-event jobs = %d, want the 1 queued before the purge", jobs)
	}
}

// The worker starts the purge on its own: the queue inserts it at start and
// the job deletes the old event.
func TestAWorkerPurgesTheOldEventsWhenItStarts(t *testing.T) {
	f := newFixture(t)
	f.storedAt(t, "old", time.Now().Add(-90*24*time.Hour))
	f.storedAt(t, "recent", time.Now())
	workers := river.NewWorkers()
	river.AddWorker(workers, &purgeWorker{events: f.process.events, retention: defaultRetention, now: time.Now, logger: f.process.logger})
	client, pool, err := newQueue(t.Context(), f.url, workers, defaultTimeouts, defaultConcurrency, purgeJob())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	done, unsubscribe := client.Subscribe(river.EventKindJobCompleted)
	t.Cleanup(unsubscribe)
	if err := client.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Stop(context.Background()) })

	waitFor(t, done, 1)

	if rows := dbtest.Count(t, f.db, "SELECT count(*) FROM events WHERE provider_id = 'old'"); rows != 0 {
		t.Errorf("old events left = %d, want 0", rows)
	}
	if rows := dbtest.Count(t, f.db, "SELECT count(*) FROM events WHERE provider_id = 'recent'"); rows != 1 {
		t.Errorf("recent events left = %d, want 1", rows)
	}
}
