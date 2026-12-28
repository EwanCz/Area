package events_test

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
)

func newStore(t *testing.T) (*events.Store, *gorm.DB) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	store, err := events.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	return store, db
}

func delivery(subscription, id string) *events.Event {
	return &events.Event{
		Service:      "github",
		Subscription: subscription,
		ProviderID:   id,
		Type:         "github.pull_request_opened",
		Data:         node.Values{"number": 7.0, "title": "Add hooks"},
	}
}

// counts returns the number of stored events and of queued jobs.
func counts(t *testing.T, db *gorm.DB) (rows, jobs int) {
	t.Helper()
	return dbtest.Count(t, db, "SELECT count(*) FROM events"), dbtest.Count(t, db, "SELECT count(*) FROM river_job")
}

func TestSaveStoresTheEventAndQueuesItsJob(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	e := delivery("42", "a")

	created, err := store.Save(t.Context(), e)
	if err != nil || !created {
		t.Fatalf("Save = %v, %v, want true, nil", created, err)
	}

	var stored events.Event
	if err := db.Take(&stored, "id = ?", e.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stored.Data, e.Data) || stored.Type != e.Type || stored.ReceivedAt.IsZero() {
		t.Fatalf("stored %+v, want the data and type of %+v and a reception time", stored, e)
	}
	jobs := dbtest.Count(t, db, "SELECT count(*) FROM river_job WHERE kind = 'process-event' AND args->>'event_id' = ?", e.ID.String())
	if jobs != 1 {
		t.Fatalf("jobs for the event = %d, want 1", jobs)
	}
}

func TestSaveIgnoresTheSameOccurrence(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	if _, err := store.Save(t.Context(), delivery("42", "a")); err != nil {
		t.Fatal(err)
	}

	created, err := store.Save(t.Context(), delivery("42", "a"))
	if err != nil || created {
		t.Fatalf("second Save = %v, %v, want false, nil", created, err)
	}
	// The same id from another subscription is another occurrence.
	if created, err := store.Save(t.Context(), delivery("43", "a")); err != nil || !created {
		t.Fatalf("Save of another subscription = %v, %v, want true, nil", created, err)
	}
	if rows, jobs := counts(t, db); rows != 2 || jobs != 2 {
		t.Fatalf("events = %d, jobs = %d, want 2 and 2", rows, jobs)
	}
}

func TestSaveCreatesOneEventForConcurrentDeliveries(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	var created atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		wg.Go(func() {
			<-start
			ok, err := store.Save(t.Context(), delivery("42", "a"))
			if err != nil {
				t.Error(err)
			}
			if ok {
				created.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()

	if rows, jobs := counts(t, db); created.Load() != 1 || rows != 1 || jobs != 1 {
		t.Fatalf("created = %d, events = %d, jobs = %d, want 1 each", created.Load(), rows, jobs)
	}
}

func TestSaveKeepsNoEventWhenItsJobCannotBeQueued(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	if err := db.Exec("ALTER TABLE river_job RENAME TO river_job_gone").Error; err != nil {
		t.Fatal(err)
	}

	if created, err := store.Save(t.Context(), delivery("42", "a")); err == nil || created {
		t.Fatalf("Save = %v, %v, want false and an error", created, err)
	}
	if rows := dbtest.Count(t, db, "SELECT count(*) FROM events"); rows != 0 {
		t.Fatalf("events = %d, want 0: an event without its job is never processed", rows)
	}
}

func TestGetReadsTheStoredEvent(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	e := delivery("42", "a")
	e.Resource = "1296269"
	if _, err := store.Save(t.Context(), e); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(t.Context(), e.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := *e
	want.ReceivedAt = got.ReceivedAt
	if !reflect.DeepEqual(got, want) || got.ReceivedAt.IsZero() {
		t.Fatalf("Get = %+v, want the event saved: %+v and a reception time", got, want)
	}
}

func TestGetAnswersErrNotFoundForAnEventNotStored(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	if _, err := store.Get(t.Context(), uuid.New()); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("Get of an event not stored = %v, want ErrNotFound", err)
	}
}

func TestSaveAllStoresEveryNewEventAndRunsAfterInTheSameTransaction(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	if _, err := store.Save(t.Context(), delivery("42", "known")); err != nil {
		t.Fatal(err)
	}
	ranAfter := false
	list := []*events.Event{delivery("42", "known"), delivery("42", "new-1"), delivery("42", "new-2")}

	created, err := store.SaveAll(t.Context(), list, func(tx *gorm.DB) error {
		ranAfter = true
		// The new events are already there for the step that moves a cursor.
		if n := dbtest.Count(t, tx, "SELECT count(*) FROM events"); n != 3 {
			t.Errorf("events seen by after = %d, want 3 (one known, two new)", n)
		}
		return nil
	})
	if err != nil || created != 2 || !ranAfter {
		t.Fatalf("SaveAll = %d, %v (after ran: %v), want 2 new events and after run", created, err, ranAfter)
	}
	if rows, jobs := counts(t, db); rows != 3 || jobs != 3 {
		t.Errorf("events and jobs = %d and %d, want 3 and 3: the known event queues nothing again", rows, jobs)
	}
}

func TestSaveAllOfNothingStillRunsAfter(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	ranAfter := false
	created, err := store.SaveAll(t.Context(), nil, func(*gorm.DB) error { ranAfter = true; return nil })
	if err != nil || created != 0 || !ranAfter {
		t.Errorf("SaveAll of no event = %d, %v (after ran: %v), want 0, nil and after run: a poll that found nothing still moves its cursor", created, err, ranAfter)
	}
}

func TestSaveAllWritesNothingWhenAfterFails(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	failure := errors.New("the cursor could not be moved")

	_, err := store.SaveAll(t.Context(), []*events.Event{delivery("42", "a"), delivery("42", "b")}, func(*gorm.DB) error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("SaveAll error = %v, want it to wrap %v", err, failure)
	}
	if rows, jobs := counts(t, db); rows != 0 || jobs != 0 {
		t.Errorf("events and jobs after a failed after = %d and %d, want none: the cursor must not move past events that were not stored", rows, jobs)
	}
}

// Two searches of one user can match one email: each search is its own key, the
// subscription of its events, so the same message id is one event under each.
func TestTheSameMessageUnderTwoKeysIsTwoEvents(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	list := []*events.Event{delivery("a@x.y/search-1", "message-7"), delivery("a@x.y/search-2", "message-7")}

	created, err := store.SaveAll(t.Context(), list, nil)
	if err != nil || created != 2 {
		t.Fatalf("SaveAll = %d, %v, want 2 events: one per key", created, err)
	}
	if rows, jobs := counts(t, db); rows != 2 || jobs != 2 {
		t.Errorf("events and jobs = %d and %d, want 2 and 2", rows, jobs)
	}
	// The same message polled again under either key stores nothing more.
	if created, err := store.SaveAll(t.Context(), list, nil); err != nil || created != 0 {
		t.Errorf("SaveAll of the same two = %d, %v, want 0 new", created, err)
	}
}

// receivedAt stores an event and sets the time it was received.
func receivedAt(t *testing.T, store *events.Store, db *gorm.DB, id string, at time.Time) {
	t.Helper()
	e := delivery("42", id)
	if _, err := store.Save(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE events SET received_at = ? WHERE id = ?", at, e.ID).Error; err != nil {
		t.Fatal(err)
	}
}

// remaining returns the provider ids of the events still stored, sorted.
func remaining(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var ids []string
	if err := db.Raw("SELECT provider_id FROM events ORDER BY provider_id").Scan(&ids).Error; err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestDeleteBeforeKeepsTheEventReceivedAtTheCutoffAndDeletesTheOnesBefore(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	cutoff := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	receivedAt(t, store, db, "a-long-ago", cutoff.AddDate(-1, 0, 0))
	receivedAt(t, store, db, "b-just-before", cutoff.Add(-time.Microsecond)) // the finest time PostgreSQL keeps
	receivedAt(t, store, db, "c-at-the-cutoff", cutoff)
	receivedAt(t, store, db, "d-just-after", cutoff.Add(time.Microsecond))

	n, err := store.DeleteBefore(t.Context(), cutoff)

	if err != nil || n != 2 {
		t.Fatalf("DeleteBefore = %d, %v, want 2, nil", n, err)
	}
	if got, want := remaining(t, db), []string{"c-at-the-cutoff", "d-just-after"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("events left = %v, want %v", got, want)
	}
}

func TestDeleteBeforeOnNoEventDeletesNothing(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	if n, err := store.DeleteBefore(t.Context(), time.Now()); err != nil || n != 0 {
		t.Fatalf("DeleteBefore on an empty table = %d, %v, want 0, nil", n, err)
	}
}

// One batch holds events.DeleteBatch events: a backlog of exactly one batch
// and of one batch plus one are the two sizes where a loop that stops too
// early or too late is wrong.
func TestDeleteBeforeDeletesABacklogOfOneBatchAndOfOneBatchPlusOne(t *testing.T) {
	t.Parallel()
	for _, size := range []int{events.DeleteBatch, events.DeleteBatch + 1} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			store, db := newStore(t)
			old := time.Now().Add(-time.Hour)
			err := db.Exec(`INSERT INTO events (service, subscription, provider_id, type, data, received_at)
				SELECT 'github', '42', 'old-' || n, 'github.pull_request_opened', '{}', ? FROM generate_series(1, ?) n`, old, size).Error
			if err != nil {
				t.Fatal(err)
			}
			receivedAt(t, store, db, "recent", time.Now())

			n, err := store.DeleteBefore(t.Context(), time.Now().Add(-time.Minute))

			if err != nil || n != int64(size) {
				t.Fatalf("DeleteBefore = %d, %v, want %d, nil", n, err, size)
			}
			if got := remaining(t, db); !reflect.DeepEqual(got, []string{"recent"}) {
				t.Fatalf("events left = %v, want only the recent one", got)
			}
		})
	}
}

// The unique constraint is what recognises a delivery arriving again: once the
// event is gone, the same occurrence is a new one. The retention is longer
// than the time a provider redelivers, which is why this is acceptable.
func TestAnOccurrenceReceivedAfterItsEventWasDeletedIsStoredAgain(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	receivedAt(t, store, db, "a", time.Now().Add(-time.Hour))
	if _, err := store.DeleteBefore(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}

	if created, err := store.Save(t.Context(), delivery("42", "a")); err != nil || !created {
		t.Fatalf("Save after the purge = %v, %v, want true, nil", created, err)
	}
}

// Two polls that found the same occurrences in opposite orders must not wait
// for each other's rows: without a fixed writing order PostgreSQL aborts one
// of them with a deadlock. 200 events make the crossing certain.
func TestSaveAllOfTheSameOccurrencesInOppositeOrdersFailsForNeither(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	const n = 200
	forward := make([]*events.Event, n)
	backward := make([]*events.Event, n)
	for i := range n {
		forward[i] = delivery("42", fmt.Sprintf("message-%03d", i))
		backward[n-1-i] = delivery("42", fmt.Sprintf("message-%03d", i))
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, list := range [][]*events.Event{forward, backward} {
		wg.Go(func() {
			<-start
			if _, err := store.SaveAll(t.Context(), list, nil); err != nil {
				t.Errorf("SaveAll: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()

	if rows, jobs := counts(t, db); rows != n || jobs != n {
		t.Fatalf("events = %d, jobs = %d, want %d each: one per occurrence", rows, jobs, n)
	}
}
