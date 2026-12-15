package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/polls"
)

// The rules of a duration variable are those of envvar.Duration; here, the name and the default.
func TestReadPollPeriod(t *testing.T) {
	t.Parallel()
	get := func(value string) func(string) string {
		return func(name string) string {
			if name != "POLL_PERIOD" {
				t.Errorf("read %s, want POLL_PERIOD", name)
			}
			return value
		}
	}
	if got, err := readPollPeriod(get("")); err != nil || got != 60*time.Second {
		t.Errorf("unset: %v, %v, want 60 seconds", got, err)
	}
	if got, err := readPollPeriod(get("2m")); err != nil || got != 2*time.Minute {
		t.Errorf("2m: %v, %v, want 2 minutes", got, err)
	}
	if _, err := readPollPeriod(get("0s")); err == nil {
		t.Error("0s: no error, want one")
	}
}

func TestPollPeriodIsRefusedBelowTenSecondsAndAcceptedFromThem(t *testing.T) {
	t.Parallel()
	get := func(value string) func(string) string { return func(string) string { return value } }
	for _, below := range []string{"1ms", "1s", "9s", "9.999s"} {
		if got, err := readPollPeriod(get(below)); err == nil {
			t.Errorf("%s: got %v with no error, want one below the minimum of 10s", below, got)
		}
	}
	for _, from := range []string{"10s", "10.001s"} {
		if _, err := readPollPeriod(get(from)); err != nil {
			t.Errorf("%s: %v, want it accepted", from, err)
		}
	}
	if defaultPollPeriod < minPollPeriod {
		t.Errorf("the default %v is below the minimum %v", defaultPollPeriod, minPollPeriod)
	}
}

// queued records the keys a tick asked to queue, and fails for the key named
// failing.
type queued struct {
	due     []polls.Args
	dueErr  error
	failing string
	keys    []polls.Args
}

func (q *queued) Due(context.Context) ([]polls.Args, error) { return q.due, q.dueErr }

func (q *queued) Queue(_ context.Context, key polls.Args) error {
	if key.Subscription == q.failing {
		return errors.New("the queue is down for this key")
	}
	q.keys = append(q.keys, key)
	return nil
}

func TestATickQueuesEveryDueKeyEvenWhenOneFails(t *testing.T) {
	t.Parallel()
	a, b, c := polls.Args{Service: "gmail", Subscription: "a"}, polls.Args{Service: "gmail", Subscription: "b"}, polls.Args{Service: "gmail", Subscription: "c"}
	q := &queued{due: []polls.Args{a, b, c}, failing: "b"}

	n, err := tick(t.Context(), q)
	if err == nil || n != 2 || !reflect.DeepEqual(q.keys, []polls.Args{a, c}) {
		t.Errorf("tick = %d, %v, queued %v; want 2, an error, and a and c queued", n, err, q.keys)
	}
}

func TestATickWithNothingDueQueuesNothing(t *testing.T) {
	t.Parallel()
	q := &queued{}
	if n, err := tick(t.Context(), q); err != nil || n != 0 || len(q.keys) != 0 {
		t.Errorf("tick = %d, %v, queued %v; want 0, nil and nothing", n, err, q.keys)
	}
}

func TestATickThatCannotListTheKeysFails(t *testing.T) {
	t.Parallel()
	if _, err := tick(t.Context(), &queued{dueErr: errors.New("database down")}); err == nil {
		t.Error("tick = nil, want the error of the database")
	}
}

// Against a database: each watched key gets one job, and a tick before the
// poll ended queues nothing more; once it ended, the next tick queues it again.
func TestTicksQueueOnePollPerWatchedKeyUntilItEnds(t *testing.T) {
	t.Parallel()
	db := dbtest.MigratedDB(t)
	store, err := polls.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"a@x.y/1", "b@x.y/1"} {
		if err := db.Create(&polls.Cursor{Service: "gmail", Subscription: key, Since: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
	}
	jobs := func() int { return dbtest.Count(t, db, "SELECT count(*) FROM river_job WHERE kind = 'poll'") }

	for range 2 {
		if _, err := tick(t.Context(), store); err != nil {
			t.Fatal(err)
		}
	}
	if got := jobs(); got != 2 {
		t.Fatalf("poll jobs after two ticks = %d, want 2: one per key", got)
	}
	if err := db.Exec("UPDATE river_job SET state = 'completed', finalized_at = now() WHERE args->>'subscription' = 'a@x.y/1'").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := tick(t.Context(), store); err != nil {
		t.Fatal(err)
	}
	if got := jobs(); got != 3 {
		t.Errorf("poll jobs after the poll of a ended and a tick = %d, want 3", got)
	}
}
