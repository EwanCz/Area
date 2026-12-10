package runs_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// fixture is a database of its own holding the users the test names, each
// with one workflow.
//
// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
type fixture struct {
	db        *gorm.DB
	store     *runs.Store
	workflows map[string]workflows.Workflow // by user name
}

func newFixture(t *testing.T, names ...string) fixture {
	t.Helper()
	db := dbtest.MigratedDB(t)
	store, err := runs.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{db: db, store: store, workflows: map[string]workflows.Workflow{}}
	for _, name := range names {
		u := users.User{Username: name, Email: name + "@example.com", PasswordHash: "not read by these tests"}
		if err := users.NewStore(db).Create(t.Context(), &u); err != nil {
			t.Fatal(err)
		}
		f.workflows[name] = f.newWorkflow(t, u.ID)
	}
	return f
}

func (f fixture) newWorkflow(t *testing.T, userID uuid.UUID) workflows.Workflow {
	t.Helper()
	w := workflows.Workflow{UserID: userID, Name: "Mail me", Definition: workflows.Definition{
		Trigger: workflows.Step{ID: "trigger", Type: "fake.opened"},
	}}
	if err := workflows.NewStore(f.db).Create(t.Context(), &w); err != nil {
		t.Fatal(err)
	}
	return w
}

// newEvent stores an event and returns its id.
func (f fixture) newEvent(t *testing.T, providerID string) uuid.UUID {
	t.Helper()
	store, err := events.NewStore(f.db)
	if err != nil {
		t.Fatal(err)
	}
	e := events.Event{Service: "github", Subscription: "42", ProviderID: providerID, Type: "fake.opened", Data: node.Values{}}
	if _, err := store.Save(t.Context(), &e); err != nil {
		t.Fatal(err)
	}
	return e.ID
}

func (f fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Raw(query, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// runJobs counts the run-workflow jobs; the process-event jobs of newEvent are
// not theirs.
func (f fixture) runJobs(t *testing.T) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM river_job WHERE kind = 'run-workflow'")
}

func (f fixture) create(t *testing.T, w workflows.Workflow, eventID *uuid.UUID) runs.Run {
	t.Helper()
	r, created, err := f.store.Create(t.Context(), w, eventID, node.Values{"author": "octocat"})
	if err != nil || !created {
		t.Fatalf("Create = %v, %v, want a new run", created, err)
	}
	return r
}

func TestCreateRecordsAQueuedRunAndQueuesItsJobWithoutExecutingIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	w := f.workflows["bob"]
	trigger := node.Values{"author": "octocat", "number": 7.0}

	r, created, err := f.store.Create(t.Context(), w, nil, trigger)
	if err != nil || !created {
		t.Fatalf("Create = %v, %v, want a new run", created, err)
	}

	stored, err := f.store.Get(t.Context(), w.UserID, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != runs.StatusQueued || stored.WorkflowID != w.ID || stored.UserID != w.UserID ||
		!reflect.DeepEqual(stored.TriggerData, trigger) || stored.EventID != nil || stored.Error != nil || stored.CreatedAt.IsZero() {
		t.Fatalf("stored run = %+v, want queued, of workflow %s, with the trigger data %v and a creation time", stored, w.ID, trigger)
	}

	// The job holds the run id and nothing else, and no worker took it: the run
	// was recorded, not executed.
	var job struct {
		Args    []byte
		State   string
		Attempt int
	}
	if err := f.db.Raw("SELECT args, state, attempt FROM river_job WHERE kind = 'run-workflow'").Scan(&job).Error; err != nil {
		t.Fatal(err)
	}
	var args map[string]any
	if err := json.Unmarshal(job.Args, &args); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"run_id": r.ID.String()}; !reflect.DeepEqual(args, want) {
		t.Errorf("job args = %v, want %v", args, want)
	}
	if job.State != "available" || job.Attempt != 0 {
		t.Errorf("job state = %s, attempt %d, want available and never attempted", job.State, job.Attempt)
	}
	if n := f.runJobs(t); n != 1 {
		t.Errorf("run-workflow jobs = %d, want 1", n)
	}
}

func TestCreateStartsAWorkflowOncePerEvent(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	w := f.workflows["bob"]
	event := f.newEvent(t, "a")
	f.create(t, w, &event)

	r, created, err := f.store.Create(t.Context(), w, &event, node.Values{"author": "octocat"})
	if err != nil || created || r.ID != uuid.Nil {
		t.Fatalf("second Create = %+v, %v, %v, want no run and no error", r, created, err)
	}
	if n := f.count(t, "SELECT count(*) FROM runs"); n != 1 {
		t.Errorf("runs = %d, want 1", n)
	}
	if n := f.runJobs(t); n != 1 {
		t.Errorf("run-workflow jobs = %d, want 1", n)
	}
}

func TestCreateStartsEveryWorkflowOfAnEvent(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	event := f.newEvent(t, "a")
	f.create(t, f.workflows["bob"], &event)
	f.create(t, f.newWorkflow(t, f.workflows["bob"].UserID), &event)

	if n := f.runJobs(t); n != 2 {
		t.Errorf("run-workflow jobs = %d, want 2", n)
	}
}

func TestCreateWithoutEventIsNeverADuplicate(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	f.create(t, f.workflows["bob"], nil)
	f.create(t, f.workflows["bob"], nil)

	if n := f.runJobs(t); n != 2 {
		t.Errorf("run-workflow jobs = %d, want 2", n)
	}
}

func TestCreateWritesNeitherTheRunNorTheJobAlone(t *testing.T) {
	t.Parallel()

	t.Run("the job cannot be queued", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, "bob")
		if err := f.db.Exec("DROP TABLE river_job").Error; err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.store.Create(t.Context(), f.workflows["bob"], nil, nil); err == nil {
			t.Fatal("Create = nil error, want the error of the queue")
		}
		if n := f.count(t, "SELECT count(*) FROM runs"); n != 0 {
			t.Errorf("runs = %d, want 0", n)
		}
	})

	t.Run("the run cannot be written", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, "bob")
		gone := f.workflows["bob"]
		gone.ID = uuid.New() // no such workflow: the foreign key refuses the run
		if _, _, err := f.store.Create(t.Context(), gone, nil, nil); err == nil {
			t.Fatal("Create = nil error, want the error of the foreign key")
		}
		if n := f.runJobs(t); n != 0 {
			t.Errorf("run-workflow jobs = %d, want 0", n)
		}
	})
}

func TestARunOutlivesItsEventButNotItsWorkflow(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	w := f.workflows["bob"]
	event := f.newEvent(t, "a")
	r := f.create(t, w, &event)

	if err := f.db.Exec("DELETE FROM events").Error; err != nil {
		t.Fatal(err)
	}
	kept, err := f.store.Get(t.Context(), w.UserID, r.ID)
	if err != nil || kept.EventID != nil || kept.TriggerData["author"] != "octocat" {
		t.Fatalf("run after its event is deleted = %+v, %v, want it kept with its trigger data and no event", kept, err)
	}

	if err := workflows.NewStore(f.db).Delete(t.Context(), w.UserID, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Get(t.Context(), w.UserID, r.ID); !errors.Is(err, runs.ErrNotFound) {
		t.Fatalf("Get after the workflow is deleted = %v, want ErrNotFound", err)
	}
}

func TestGetOnlyFindsTheRunsOfItsUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob", "eve")
	r := f.create(t, f.workflows["bob"], nil)

	if _, err := f.store.Get(t.Context(), f.workflows["eve"].UserID, r.ID); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("Get by another user = %v, want ErrNotFound", err)
	}
	if _, err := f.store.Get(t.Context(), f.workflows["bob"].UserID, uuid.New()); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("Get of an unknown id = %v, want ErrNotFound", err)
	}
}

func TestListPagesTheRunsNewestFirst(t *testing.T) {
	t.Parallel()
	const pageSize = 3
	cases := []struct {
		runs, offset int
		wantPage     []int // indexes of the runs in creation order
	}{
		{runs: 0, offset: 0, wantPage: nil},
		{runs: 1, offset: 0, wantPage: []int{0}},
		{runs: pageSize, offset: 0, wantPage: []int{2, 1, 0}},
		{runs: pageSize + 1, offset: 0, wantPage: []int{3, 2, 1}},
		{runs: pageSize + 1, offset: pageSize, wantPage: []int{0}},
		{runs: pageSize + 1, offset: pageSize + 1, wantPage: nil},
		{runs: pageSize + 1, offset: 100, wantPage: nil},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%d runs from %d", c.runs, c.offset), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, "bob")
			w := f.workflows["bob"]
			created := make([]uuid.UUID, c.runs)
			base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
			for i := range created {
				created[i] = f.create(t, w, nil).ID
				// Runs created in one millisecond would be ordered by id only.
				if err := f.db.Exec("UPDATE runs SET created_at = ? WHERE id = ?", base.Add(time.Duration(i)*time.Minute), created[i]).Error; err != nil {
					t.Fatal(err)
				}
			}

			page, total, err := f.store.List(t.Context(), w.UserID, w.ID, pageSize, c.offset)
			if err != nil {
				t.Fatal(err)
			}
			if total != int64(c.runs) {
				t.Errorf("total = %d, want %d", total, c.runs)
			}
			got := make([]uuid.UUID, len(page))
			for i, r := range page {
				got[i] = r.ID
			}
			want := make([]uuid.UUID, len(c.wantPage))
			for i, idx := range c.wantPage {
				want[i] = created[idx]
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("page = %v, want %v", got, want)
			}
		})
	}
}

func TestListShowsNoRunOfAnotherUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob", "eve")
	bob := f.workflows["bob"]
	f.create(t, bob, nil)

	page, total, err := f.store.List(t.Context(), f.workflows["eve"].UserID, bob.ID, 20, 0)
	if err != nil || len(page) != 0 || total != 0 {
		t.Fatalf("List of bob's workflow by eve = %v, %d, %v, want nothing", page, total, err)
	}
}
