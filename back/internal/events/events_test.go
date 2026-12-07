package events_test

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
)

func newStore(t *testing.T) (*events.Store, *gorm.DB) {
	t.Helper()
	db, err := database.OpenMigrated(t.Context(), dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbtest.Close(db) })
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

func count(t *testing.T, db *gorm.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.Raw(query, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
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
	jobs := count(t, db, "SELECT count(*) FROM river_job WHERE kind = 'process-event' AND args->>'event_id' = ?", e.ID.String())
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
	if rows, jobs := count(t, db, "SELECT count(*) FROM events"), count(t, db, "SELECT count(*) FROM river_job"); rows != 2 || jobs != 2 {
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

	if rows, jobs := count(t, db, "SELECT count(*) FROM events"), count(t, db, "SELECT count(*) FROM river_job"); created.Load() != 1 || rows != 1 || jobs != 1 {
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
	if rows := count(t, db, "SELECT count(*) FROM events"); rows != 0 {
		t.Fatalf("events = %d, want 0: an event without its job is never processed", rows)
	}
}
