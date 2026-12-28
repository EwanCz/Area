package runs_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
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
	for i, id := range dbtest.Users(t, db, names...) {
		f.workflows[names[i]] = f.newWorkflow(t, id)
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

// runJobs counts the run-workflow jobs; the process-event jobs of newEvent are
// not theirs.
func (f fixture) runJobs(t *testing.T) int {
	t.Helper()
	return dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'run-workflow'")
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
	if n := dbtest.Count(t, f.db, "SELECT count(*) FROM runs"); n != 1 {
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

func TestStartedByListsTheWorkflowsAnEventStarted(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob", "eve")
	event, other := f.newEvent(t, "a"), f.newEvent(t, "b")
	if got, err := f.store.StartedBy(t.Context(), event); err != nil || len(got) != 0 {
		t.Fatalf("StartedBy of an event that started nothing = %v, %v, want none", got, err)
	}
	f.create(t, f.workflows["bob"], &event)
	f.create(t, f.workflows["eve"], &event)
	f.create(t, f.newWorkflow(t, f.workflows["bob"].UserID), &other)
	f.create(t, f.workflows["bob"], nil)

	got, err := f.store.StartedBy(t.Context(), event)
	bob, eve := f.workflows["bob"].ID, f.workflows["eve"].ID
	if err != nil || len(got) != 2 || !slices.Contains(got, bob) || !slices.Contains(got, eve) {
		t.Fatalf("StartedBy = %v, %v, want the workflows of bob and eve, %v and %v", got, err, bob, eve)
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
		if n := dbtest.Count(t, f.db, "SELECT count(*) FROM runs"); n != 0 {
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

func TestStartMarksAQueuedRunRunningOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	created := f.create(t, f.workflows["bob"], nil)

	started, err := f.store.Start(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != runs.StatusRunning || started.StartedAt == nil || started.TriggerData["author"] != "octocat" {
		t.Fatalf("Start = %+v, want the run running, with its start time and its trigger data", started)
	}

	// The job of a worker that stopped halfway runs again: the run stays
	// running, started when it was first.
	again, err := f.store.Start(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != runs.StatusRunning || !again.StartedAt.Equal(*started.StartedAt) {
		t.Fatalf("second Start = %+v, want running since %v", again, *started.StartedAt)
	}
}

func TestStartLeavesAnEndedRunAsItIs(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	created := f.create(t, f.workflows["bob"], nil)
	if err := f.store.Finish(t.Context(), created.ID, engine.Result{Status: engine.StatusSucceeded}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.Start(t.Context(), created.ID); !errors.Is(err, runs.ErrEnded) {
		t.Fatalf("Start of an ended run = %v, want ErrEnded", err)
	}
	r, err := f.store.Get(t.Context(), f.workflows["bob"].UserID, created.ID)
	if err != nil || r.Status != runs.StatusSucceeded || r.StartedAt != nil {
		t.Fatalf("run after Start = %+v, %v, want it succeeded and never started", r, err)
	}
}

func TestStartAndFinishOfAnUnknownRun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.store.Start(t.Context(), uuid.New()); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("Start = %v, want ErrNotFound", err)
	}
	if err := f.store.Finish(t.Context(), uuid.New(), engine.Result{Status: engine.StatusSucceeded}); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("Finish = %v, want ErrNotFound", err)
	}
}

var errBoom = errors.New("boom")

func TestFinishRecordsTheStepsOfTheRun(t *testing.T) {
	t.Parallel()
	trigger := engine.StepResult{ID: "trigger", Type: "fake.opened", Keys: node.Values{"author": "octocat"}}
	sent := engine.StepResult{ID: "n1", Type: "fake.send", Params: node.Values{"to": "bob"}, Keys: node.Values{"id": "42"}}
	wantTrigger := runs.Step{Position: 0, ID: "trigger", Type: "fake.opened", Status: runs.StatusSucceeded, Keys: new(node.Values{"author": "octocat"})}
	wantSent := runs.Step{Position: 1, ID: "n1", Type: "fake.send", Status: runs.StatusSucceeded, Params: new(node.Values{"to": "bob"}), Keys: new(node.Values{"id": "42"})}
	cases := []struct {
		name       string
		result     engine.Result
		wantStatus runs.Status
		wantError  *string
		wantSteps  []runs.Step
	}{
		{
			name:       "succeeded",
			result:     engine.Result{Status: engine.StatusSucceeded, Steps: []engine.StepResult{trigger, sent}},
			wantStatus: runs.StatusSucceeded,
			wantSteps:  []runs.Step{wantTrigger, wantSent},
		},
		{
			name: "failed at the second node",
			result: engine.Result{Status: engine.StatusFailed, Err: fmt.Errorf("step %q: %w", "n2", errBoom), Steps: []engine.StepResult{
				trigger, sent, {ID: "n2", Type: "fake.send", Params: node.Values{"to": "eve"}, Err: errBoom},
			}},
			wantStatus: runs.StatusFailed,
			wantError:  new(`step "n2": boom`),
			wantSteps: []runs.Step{wantTrigger, wantSent, {
				Position: 2, ID: "n2", Type: "fake.send", Status: runs.StatusFailed, Params: new(node.Values{"to": "eve"}), Error: new("boom"),
			}},
		},
		{
			// A service it needs is not connected: no node ran.
			name:       "refused before any node",
			result:     engine.Result{Status: engine.StatusFailed, Err: errBoom, Steps: []engine.StepResult{trigger}},
			wantStatus: runs.StatusFailed,
			wantError:  new("boom"),
			wantSteps:  []runs.Step{wantTrigger},
		},
		{
			name:       "failed without a reason nor a step",
			result:     engine.Result{Status: engine.StatusFailed},
			wantStatus: runs.StatusFailed,
			wantError:  new("the run failed"),
			wantSteps:  []runs.Step{},
		},
		{
			name: "with U+0000 and invalid UTF-8 from a third party",
			result: engine.Result{Status: engine.StatusFailed, Err: errors.New("bad\x00 \xff"), Steps: []engine.StepResult{
				{ID: "n1", Type: "fake.send", Keys: node.Values{"a\x00": "b\x00", "c": "\xfe"}},
				{ID: "n2", Type: "fake.send", Err: errors.New("no\x00 \xff")},
			}},
			wantStatus: runs.StatusFailed,
			wantError:  new("bad� �"),
			wantSteps: []runs.Step{
				{Position: 0, ID: "n1", Type: "fake.send", Status: runs.StatusSucceeded, Keys: new(node.Values{"a�": "b�", "c": "�"})},
				{Position: 1, ID: "n2", Type: "fake.send", Status: runs.StatusFailed, Error: new("no� �")},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, "bob")
			w := f.workflows["bob"]
			created := f.create(t, w, nil)
			if _, err := f.store.Start(t.Context(), created.ID); err != nil {
				t.Fatal(err)
			}

			if err := f.store.Finish(t.Context(), created.ID, c.result); err != nil {
				t.Fatal(err)
			}

			r, err := f.store.Get(t.Context(), w.UserID, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != c.wantStatus || r.FinishedAt == nil || r.StartedAt == nil || r.FinishedAt.Before(*r.StartedAt) {
				t.Errorf("run = %s, started %v, finished %v, want %s, finished after it started", r.Status, r.StartedAt, r.FinishedAt, c.wantStatus)
			}
			if !reflect.DeepEqual(r.Error, c.wantError) {
				t.Errorf("error = %v, want %v", deref(r.Error), deref(c.wantError))
			}
			for i := range r.Steps {
				if r.Steps[i].RunID != created.ID {
					t.Errorf("step %d belongs to run %s, want %s", i, r.Steps[i].RunID, created.ID)
				}
				r.Steps[i].RunID = uuid.Nil
			}
			if !reflect.DeepEqual(r.Steps, c.wantSteps) {
				t.Errorf("steps = %s, want %s", show(r.Steps), show(c.wantSteps))
			}
			// A value a step does not have is NULL, not the JSON null.
			if n := dbtest.Count(t, f.db, "SELECT count(*) FROM run_steps WHERE params = 'null' OR keys = 'null'"); n != 0 {
				t.Errorf("%d steps hold a JSON null, want NULL", n)
			}
		})
	}
}

func TestFinishKeepsWhatTheFirstEndRecorded(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	w := f.workflows["bob"]
	created := f.create(t, w, nil)
	if err := f.store.Finish(t.Context(), created.ID, engine.Result{Status: engine.StatusSucceeded}); err != nil {
		t.Fatal(err)
	}
	first, err := f.store.Get(t.Context(), w.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}

	again := engine.Result{Status: engine.StatusFailed, Err: errBoom, Steps: []engine.StepResult{{ID: "trigger", Type: "fake.opened"}}}
	if err := f.store.Finish(t.Context(), created.ID, again); err != nil {
		t.Fatalf("second Finish = %v, want nil", err)
	}
	if n := dbtest.Count(t, f.db, "SELECT count(*) FROM run_steps"); n != 0 {
		t.Errorf("steps after a second Finish = %d, want 0: the run had ended", n)
	}
	second, err := f.store.Get(t.Context(), w.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if second.Status != runs.StatusSucceeded || second.Error != nil || !second.FinishedAt.Equal(*first.FinishedAt) {
		t.Fatalf("run after a second Finish = %+v, want it as the first left it", second)
	}
}

func TestFinishKeepsAStepAlreadyRecorded(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	w := f.workflows["bob"]
	created := f.create(t, w, nil)
	// A step marked done before the run ended, as a worker that records each
	// step when it ends would (ADR 0003).
	if err := f.db.Exec(`INSERT INTO run_steps (run_id, step_id, position, type, status, keys)
		VALUES (?, 'n1', 1, 'fake.send', 'succeeded', '{"id": "first"}')`, created.ID).Error; err != nil {
		t.Fatal(err)
	}

	err := f.store.Finish(t.Context(), created.ID, engine.Result{Status: engine.StatusSucceeded, Steps: []engine.StepResult{
		{ID: "trigger", Type: "fake.opened"},
		{ID: "n1", Type: "fake.send", Keys: node.Values{"id": "second"}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	r, err := f.store.Get(t.Context(), w.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 2 || r.Steps[0].ID != "trigger" || r.Steps[1].Keys == nil || (*r.Steps[1].Keys)["id"] != "first" {
		t.Fatalf("steps = %s, want the trigger then n1 as first recorded", show(r.Steps))
	}
}

func TestLatestGivesTheNewestRunOfEachWorkflow(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob", "eve")
	bob, eve := f.workflows["bob"], f.workflows["eve"]
	never := f.newWorkflow(t, bob.UserID)
	tied := f.newWorkflow(t, bob.UserID)
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	at := func(r runs.Run, d time.Duration) runs.Run {
		t.Helper()
		if err := f.db.Exec("UPDATE runs SET created_at = ? WHERE id = ?", base.Add(d), r.ID).Error; err != nil {
			t.Fatal(err)
		}
		return r
	}
	at(f.create(t, bob, nil), 0)
	newest := at(f.create(t, bob, nil), time.Minute)
	at(f.create(t, bob, nil), -time.Minute)
	// Two runs at the same time: the greater id is the newer, as List orders them.
	a, b := at(f.create(t, tied, nil), 0), at(f.create(t, tied, nil), 0)
	tieWinner := a
	if b.ID.String() > a.ID.String() {
		tieWinner = b
	}
	at(f.create(t, eve, nil), 0)

	latest, err := f.store.Latest(t.Context(), bob.UserID, []uuid.UUID{bob.ID, never.ID, tied.ID, eve.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]uuid.UUID{}
	for w, r := range latest {
		got[w] = r.ID
	}
	want := map[uuid.UUID]uuid.UUID{bob.ID: newest.ID, tied.ID: tieWinner.ID}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Latest = %v, want %v (none for the workflow that never ran nor for eve's)", got, want)
	}
	if latest[bob.ID].Status != runs.StatusQueued || latest[bob.ID].CreatedAt.IsZero() {
		t.Errorf("latest run of bob = %+v, want it queued with its creation time", latest[bob.ID])
	}

	for _, ids := range [][]uuid.UUID{nil, {}} {
		empty, err := f.store.Latest(t.Context(), bob.UserID, ids)
		if err != nil || len(empty) != 0 {
			t.Errorf("Latest(%v) = %v, %v, want nothing", ids, empty, err)
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// show prints steps with the values behind their pointers.
func show(steps []runs.Step) string {
	b, _ := json.Marshal(steps)
	return string(b)
}

func TestRecordStepCommitsEachStepAndRecordedStepsGivesThemBack(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	w := f.workflows["bob"]
	created := f.create(t, w, nil)

	none, err := f.store.RecordedSteps(t.Context(), created.ID)
	if err != nil || len(none) != 0 {
		t.Fatalf("RecordedSteps of a run without a step = %v, %v; want none and no error", none, err)
	}

	record := func(position int, st engine.StepResult) {
		t.Helper()
		if err := f.store.RecordStep(t.Context(), created.ID, position, st); err != nil {
			t.Fatalf("RecordStep(%d, %s) = %v", position, st.ID, err)
		}
	}
	record(0, engine.StepResult{ID: "trigger", Type: "fake.opened", Keys: node.Values{"author": "octocat"}})
	record(1, engine.StepResult{ID: "n1", Type: "fake.send", Params: node.Values{"to": "a"}, Keys: node.Values{"id": "first"}})
	// A second record of n1, as a replay that ran it again would send: the
	// first one stays.
	record(1, engine.StepResult{ID: "n1", Type: "fake.send", Params: node.Values{"to": "a"}, Keys: node.Values{"id": "second"}})
	record(2, engine.StepResult{ID: "n2", Type: "fake.send", Params: node.Values{"to": "b"}, Err: errors.New("the partner answered 500\u0000")})

	got, err := f.store.RecordedSteps(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.StepResult{
		{ID: "trigger", Type: "fake.opened", Keys: node.Values{"author": "octocat"}},
		{ID: "n1", Type: "fake.send", Params: node.Values{"to": "a"}, Keys: node.Values{"id": "first"}},
		{ID: "n2", Type: "fake.send", Params: node.Values{"to": "b"}, Err: errors.New("the partner answered 500�")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RecordedSteps =\n%+v\nwant\n%+v", got, want)
	}

	// The run's history shows the steps while it is not finished.
	r, err := f.store.Get(t.Context(), w.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != runs.StatusQueued || len(r.Steps) != 3 || r.Steps[2].Status != runs.StatusFailed {
		t.Fatalf("run %s with steps %s, want queued with the three steps", r.Status, show(r.Steps))
	}

	// Finish with the same steps writes the status, and no second row.
	if err := f.store.Finish(t.Context(), created.ID, engine.Result{Status: engine.StatusFailed, Err: errBoom, Steps: want}); err != nil {
		t.Fatal(err)
	}
	if n := dbtest.Count(t, f.db, "SELECT count(*) FROM run_steps"); n != 3 {
		t.Fatalf("%d steps after Finish, want 3", n)
	}
}

// The code of a failure is stored with the text, comes back with it when a run
// resumes, and is read by the history; a failure without code stores none.
func TestTheCodeOfAFailedStepIsRecordedAndComesBackWhenTheRunResumes(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "bob")
	w := f.workflows["bob"]
	created := f.create(t, w, nil)

	coded := node.Fail("discord.rate_limited", errors.New("discord: rate limited"))
	steps := []engine.StepResult{
		{ID: "trigger", Type: "fake.opened", Keys: node.Values{}},
		{ID: "n1", Type: "fake.send", Params: node.Values{"to": "a"}, Err: coded},
	}
	if err := f.store.RecordStep(t.Context(), created.ID, 0, steps[0]); err != nil {
		t.Fatal(err)
	}
	if err := f.store.RecordStep(t.Context(), created.ID, 1, steps[1]); err != nil {
		t.Fatal(err)
	}

	done, err := f.store.RecordedSteps(t.Context(), created.ID)
	if err != nil || len(done) != 2 {
		t.Fatalf("RecordedSteps = %v, %v; want two steps", done, err)
	}
	if got := node.CodeOf(done[1].Err); got != "discord.rate_limited" || done[1].Err.Error() != "discord: rate limited" {
		t.Errorf("the resumed failure is %q with code %q, want its text and its code", done[1].Err, got)
	}
	if got := node.CodeOf(done[0].Err); got != "" {
		t.Errorf("a step that succeeded has the code %q", got)
	}

	// A failure without a code, and a code with U+0000 (the text is cleaned like any other).
	other := f.create(t, w, nil)
	for i, err := range []error{errors.New("boom"), node.Fail("a.b\x00c", errBoom)} {
		id := fmt.Sprintf("n%d", i)
		if err := f.store.RecordStep(t.Context(), other.ID, i, engine.StepResult{ID: id, Type: "fake.send", Err: err}); err != nil {
			t.Fatalf("RecordStep(%s) = %v", id, err)
		}
	}
	r, err := f.store.Get(t.Context(), w.UserID, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Steps[0].ErrorCode != nil || r.Steps[1].ErrorCode == nil || *r.Steps[1].ErrorCode != "a.b�c" {
		t.Errorf("codes = %v, %v; want none, then a.b�c", r.Steps[0].ErrorCode, r.Steps[1].ErrorCode)
	}

	// Finish writes the code of a step RecordStep did not record.
	third := f.create(t, w, nil)
	res := engine.Result{Status: engine.StatusFailed, Err: coded, Steps: steps}
	if err := f.store.Finish(t.Context(), third.ID, res); err != nil {
		t.Fatal(err)
	}
	got, err := f.store.Get(t.Context(), w.UserID, third.ID)
	if err != nil || got.Steps[1].ErrorCode == nil || *got.Steps[1].ErrorCode != "discord.rate_limited" {
		t.Errorf("Finish stored %+v (%v), want the code on the failed step", got.Steps, err)
	}
}
