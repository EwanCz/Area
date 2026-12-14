package events_test

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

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
	if got.ID != e.ID || got.Service != "github" || got.Subscription != "42" || got.Resource != "1296269" ||
		got.ProviderID != "a" || got.Type != "github.pull_request_opened" || !reflect.DeepEqual(got.Data, e.Data) || got.ReceivedAt.IsZero() {
		t.Fatalf("Get = %+v, want the event saved: %+v", got, e)
	}
}

func TestGetAnswersErrNotFoundForAnEventNotStored(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	e := delivery("42", "a")
	if _, err := store.Save(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DELETE FROM events WHERE id = ?", e.ID).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(t.Context(), e.ID); !errors.Is(err, events.ErrNotFound) {
		t.Fatalf("Get of a deleted event = %v, want ErrNotFound", err)
	}
}
