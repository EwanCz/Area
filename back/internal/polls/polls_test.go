package polls_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/polls"
)

func newStore(t *testing.T) (*polls.Store, *gorm.DB) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	store, err := polls.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	return store, db
}

// cursor inserts the cursor of key, as enabling a polled workflow does.
func cursor(t *testing.T, db *gorm.DB, key polls.Args, since time.Time) {
	t.Helper()
	if err := db.Create(&polls.Cursor{Service: key.Service, Subscription: key.Subscription, Since: since}).Error; err != nil {
		t.Fatal(err)
	}
}

var noon = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

func TestDueListsEveryKeyWithACursorAndNothingWhenThereIsNone(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	if got, err := store.Due(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("Due on an empty table = %v, %v, want no key", got, err)
	}
	b, a := polls.Args{Service: "gmail", Subscription: "b@x.y/1"}, polls.Args{Service: "gmail", Subscription: "a@x.y/1"}
	cursor(t, db, b, noon)
	cursor(t, db, a, noon)

	got, err := store.Due(t.Context())
	if err != nil || !reflect.DeepEqual(got, []polls.Args{a, b}) {
		t.Errorf("Due = %v, %v, want [%v %v]", got, err, a, b)
	}
}

func TestSinceReadsTheCursorOfAKeyAndAnswersNotFoundForAnother(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	key := polls.Args{Service: "gmail", Subscription: "a@x.y/1"}
	cursor(t, db, key, noon)

	got, err := store.Since(t.Context(), key)
	if err != nil || !got.Equal(noon) {
		t.Errorf("Since = %v, %v, want %v", got, err, noon)
	}
	if _, err := store.Since(t.Context(), polls.Args{Service: "gmail", Subscription: "other"}); !errors.Is(err, polls.ErrNotFound) {
		t.Errorf("Since of another key: error %v, want ErrNotFound", err)
	}
}

// A cursor that went back would read an old window again at each poll; one
// that stood still on an equal date has nothing to move.
func TestAdvanceMovesACursorForwardOnly(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	key := polls.Args{Service: "gmail", Subscription: "a@x.y/1"}
	cursor(t, db, key, noon)

	for _, c := range []struct {
		name string
		to   time.Time
		want time.Time
	}{
		{"an earlier date", noon.Add(-time.Minute), noon},
		{"the same date", noon, noon},
		{"a later date", noon.Add(time.Minute), noon.Add(time.Minute)},
	} {
		if err := db.Transaction(func(tx *gorm.DB) error { return polls.Advance(tx, key, c.to) }); err != nil {
			t.Fatal(err)
		}
		if got, _ := store.Since(t.Context(), key); !got.Equal(c.want) {
			t.Errorf("after Advance to %s, Since = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestQueueKeepsOnePollWaitingPerKeyAndQueuesAgainOnceItIsDone(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	key, other := polls.Args{Service: "gmail", Subscription: "a@x.y/1"}, polls.Args{Service: "gmail", Subscription: "b@x.y/1"}
	jobs := func() int { return dbtest.Count(t, db, "SELECT count(*) FROM river_job WHERE kind = 'poll'") }

	for range 2 {
		if err := store.Queue(t.Context(), key); err != nil {
			t.Fatal(err)
		}
	}
	if got := jobs(); got != 1 {
		t.Fatalf("poll jobs after queueing one key twice = %d, want 1", got)
	}
	if err := store.Queue(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	if got := jobs(); got != 2 {
		t.Fatalf("poll jobs after another key = %d, want 2", got)
	}

	// The poll of key ended: the next period queues it again.
	if err := db.Exec("UPDATE river_job SET state = 'completed', finalized_at = now() WHERE args->>'subscription' = ?", key.Subscription).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.Queue(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if got := jobs(); got != 3 {
		t.Errorf("poll jobs after the first completed and was queued again = %d, want 3", got)
	}
}

func TestAPollJobIsTriedOnce(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	if err := store.Queue(t.Context(), polls.Args{Service: "gmail", Subscription: "a@x.y/1"}); err != nil {
		t.Fatal(err)
	}
	if got := dbtest.Count(t, db, "SELECT count(*) FROM river_job WHERE kind = 'poll' AND max_attempts = 1"); got != 1 {
		t.Errorf("poll jobs with max_attempts = 1: %d, want 1", got)
	}
}
