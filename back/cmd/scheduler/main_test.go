package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/polls"
)

func TestReadPollPeriod(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, value string
		want        time.Duration
		wantErr     bool
	}{
		{"unset takes 60 seconds", "", 60 * time.Second, false},
		{"a duration", "2m", 2 * time.Minute, false},
		{"one nanosecond is the smallest positive", "1ns", time.Nanosecond, false},
		{"zero is refused", "0s", 0, true},
		{"a negative duration is refused", "-5s", 0, true},
		{"a number without unit is refused", "60", 0, true},
		{"text is refused", "often", 0, true},
	} {
		got, err := readPollPeriod(func(name string) string {
			if name != "POLL_PERIOD" {
				t.Errorf("read %s, want POLL_PERIOD", name)
			}
			return c.value
		})
		if got != c.want || (err != nil) != c.wantErr {
			t.Errorf("%s: readPollPeriod(%q) = %v, %v; want %v, error %v", c.name, c.value, got, err, c.want, c.wantErr)
		}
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

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestATickQueuesEveryDueKeyEvenWhenOneFails(t *testing.T) {
	t.Parallel()
	a, b, c := polls.Args{Service: "gmail", Subscription: "a"}, polls.Args{Service: "gmail", Subscription: "b"}, polls.Args{Service: "gmail", Subscription: "c"}
	q := &queued{due: []polls.Args{a, b, c}, failing: "b"}

	n, err := tick(t.Context(), q, quiet)
	if err == nil || n != 2 || !reflect.DeepEqual(q.keys, []polls.Args{a, c}) {
		t.Errorf("tick = %d, %v, queued %v; want 2, an error, and a and c queued", n, err, q.keys)
	}
}

func TestATickWithNothingDueQueuesNothing(t *testing.T) {
	t.Parallel()
	q := &queued{}
	if n, err := tick(t.Context(), q, quiet); err != nil || n != 0 || len(q.keys) != 0 {
		t.Errorf("tick = %d, %v, queued %v; want 0, nil and nothing", n, err, q.keys)
	}
}

func TestATickThatCannotListTheKeysFails(t *testing.T) {
	t.Parallel()
	if _, err := tick(t.Context(), &queued{dueErr: errors.New("database down")}, quiet); err == nil {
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
		if _, err := tick(t.Context(), store, quiet); err != nil {
			t.Fatal(err)
		}
	}
	if got := jobs(); got != 2 {
		t.Fatalf("poll jobs after two ticks = %d, want 2: one per key", got)
	}
	if err := db.Exec("UPDATE river_job SET state = 'completed', finalized_at = now() WHERE args->>'subscription' = 'a@x.y/1'").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := tick(t.Context(), store, quiet); err != nil {
		t.Fatal(err)
	}
	if got := jobs(); got != 3 {
		t.Errorf("poll jobs after the poll of a ended and a tick = %d, want 3", got)
	}
}
