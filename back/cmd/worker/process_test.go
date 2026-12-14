package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// secret is a value of the event's data no log line may hold: it stands for
// the title of a pull request in a private repository.
const secret = "Fix the leak in the private billing code"

// labelled is a trigger whose parameter "label" narrows the events that start
// it to those whose data has the same "label": a node.Matcher.
type labelled struct{ nodetest.Fake }

func (labelled) Matches(params, data node.Values) bool { return params["label"] == data["label"] }

// guarded is the trigger vault.trig, a node.Rechecker: Recheck asks for the
// owner's token, as a connector does before calling its service, then
// answers what answers holds for that token (nil when absent). It records the
// watches it was given once it had a token. The worker never calls Watch.
type guarded struct {
	nodetest.Fake
	answers map[string]error
	seen    []recheckCall
}

var _ node.Rechecker = (*guarded)(nil)

type recheckCall struct {
	token string
	watch node.Watch
}

func (g *guarded) Watch(context.Context, node.Input) (node.Watch, error) {
	return node.Watch{}, errors.New("not called by the worker")
}

func (g *guarded) Recheck(ctx context.Context, in node.Input, w node.Watch) error {
	token, err := in.Token(ctx)
	if err != nil {
		return err
	}
	g.seen = append(g.seen, recheckCall{token, w})
	return g.answers[token]
}

// watcher creates a workflow of user whose trigger has the type typ and
// params, followed by fake.ok, and enables it watching resource of the
// trigger's service (nothing for an empty resource).
func (f fixture) watcher(t *testing.T, user uuid.UUID, typ string, params map[string]any, resource string) workflows.Workflow {
	t.Helper()
	var src *workflows.Source
	if resource != "" {
		service, _, _ := strings.Cut(typ, ".")
		src = &workflows.Source{Service: service, Watch: node.Watch{Subscription: "inst-1", Resource: resource}}
	}
	w, err := f.worker.workflows.Enable(t.Context(), f.workflow(t, user, typ, params, "fake.ok"), src)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// event stores an event of type typ about resource, as the webhook does, and
// returns its id.
func (f fixture) event(t *testing.T, typ, resource string, data node.Values) uuid.UUID {
	t.Helper()
	service, _, _ := strings.Cut(typ, ".")
	e := events.Event{Service: service, Subscription: "inst-2", Resource: resource, ProviderID: uuid.NewString(), Type: typ, Data: data}
	if _, err := f.process.events.Save(t.Context(), &e); err != nil {
		t.Fatal(err)
	}
	return e.ID
}

// processed works the process-event job of id and fails the test on an error.
func (f fixture) processed(t *testing.T, id uuid.UUID) {
	t.Helper()
	if err := f.process.Work(t.Context(), job(events.ProcessArgs{EventID: id})); err != nil {
		t.Fatalf("Work = %v, want nil", err)
	}
}

// wantStarted fails the test unless the event id started a run of each of
// want and nothing else, each with its run-workflow job.
func (f fixture) wantStarted(t *testing.T, id uuid.UUID, want ...uuid.UUID) {
	t.Helper()
	var got []uuid.UUID
	if err := f.db.Raw("SELECT workflow_id FROM runs WHERE event_id = ? ORDER BY created_at, workflow_id", id).Scan(&got).Error; err != nil {
		t.Fatal(err)
	}
	jobs := dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'run-workflow'")
	if !slices.Equal(got, want) || jobs != len(want) {
		t.Errorf("runs of %v and %d run-workflow jobs, want runs of %v and %d jobs", got, jobs, want, len(want))
	}
}

func TestAnEventQueuesOneRunOfTheWorkflowThatWatchesIt(t *testing.T) {
	f := newFixture(t)
	w := f.watcher(t, f.user, "fake.trig", nil, "42")
	data := node.Values{"number": 7.0, "title": secret}
	id := f.event(t, "fake.trig", "42", data)

	f.processed(t, id)

	var r runs.Run
	if err := f.db.Where("event_id = ?", id).Take(&r).Error; err != nil {
		t.Fatal(err)
	}
	if r.WorkflowID != w.ID || r.UserID != f.user || r.Status != runs.StatusQueued || !reflect.DeepEqual(r.TriggerData, data) {
		t.Errorf("run %+v, want a queued run of workflow %s of %s with the event's data %v", r, w.ID, f.user, data)
	}
	jobs := dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'run-workflow' AND args->>'run_id' = ?", r.ID.String())
	if jobs != 1 {
		t.Errorf("run-workflow jobs of the run = %d, want 1", jobs)
	}
	if strings.Contains(f.logs.String(), secret) {
		t.Errorf("the event's data was logged:\n%s", f.logs.String())
	}
}

func TestAnEventNoWorkflowWatchesQueuesNothing(t *testing.T) {
	f := newFixture(t)
	id := f.event(t, "fake.trig", "42", node.Values{})

	f.processed(t, id)

	f.wantStarted(t, id)
}

func TestAnEventQueuesARunForEveryWorkflowThatWatchesIt(t *testing.T) {
	f := newFixture(t)
	alice := dbtest.User(t, f.db, "alice")
	first := f.watcher(t, f.user, "fake.trig", nil, "42")
	second := f.watcher(t, alice, "fake.trig", nil, "42")
	id := f.event(t, "fake.trig", "42", node.Values{})

	f.processed(t, id)

	f.wantStarted(t, id, first.ID, second.ID)
}

// Only what a workflow watches, recorded when its user enabled it after the
// check that they may see it, starts it: never the type alone, nor what its
// trigger's parameters name.
func TestAnEventStartsNoWorkflowThatDoesNotWatchIt(t *testing.T) {
	f := newFixture(t)
	f.watcher(t, f.user, "fake.trig", nil, "43")  // another resource
	f.watcher(t, f.user, "fake.trig", nil, "")    // enabled, watching nothing
	f.watcher(t, f.user, "fake.picky", nil, "42") // another trigger type
	disabled := f.watcher(t, f.user, "fake.trig", nil, "42")
	if _, err := f.worker.workflows.Disable(t.Context(), f.user, disabled.ID); err != nil {
		t.Fatal(err)
	}
	id := f.event(t, "fake.trig", "42", node.Values{})

	f.processed(t, id)

	f.wantStarted(t, id)
}

// A trigger that is a node.Matcher narrows the workflows that watch the event
// to those its parameters accept.
func TestAMatcherTriggerNarrowsTheWorkflowsThatWatchTheEvent(t *testing.T) {
	f := newFixture(t)
	bug := f.watcher(t, f.user, "fake.picky", map[string]any{"label": "bug"}, "42")
	f.watcher(t, f.user, "fake.picky", map[string]any{"label": "docs"}, "42")
	id := f.event(t, "fake.picky", "42", node.Values{"label": "bug"})

	f.processed(t, id)

	f.wantStarted(t, id, bug.ID)
}

func TestAnEventProcessedTwiceQueuesOneRunPerWorkflow(t *testing.T) {
	f := newFixture(t)
	w := f.watcher(t, f.user, "fake.trig", nil, "42")
	id := f.event(t, "fake.trig", "42", node.Values{})

	f.processed(t, id)
	f.processed(t, id)

	f.wantStarted(t, id, w.ID)
}

func TestAnEventOfATypeNoNodeHasQueuesNothingAndSaysSo(t *testing.T) {
	f := newFixture(t)
	f.watcher(t, f.user, "fake.trig", nil, "42")
	id := f.event(t, "fake.gone", "42", node.Values{})

	f.processed(t, id)

	f.wantStarted(t, id)
	if !strings.Contains(f.logs.String(), "event of a trigger type no node has") || !strings.Contains(f.logs.String(), "type=fake.gone") {
		t.Errorf("no log line names the unknown type:\n%s", f.logs.String())
	}
}

func TestAnEventDeletedBeforeItsJobQueuesNothing(t *testing.T) {
	f := newFixture(t)
	f.watcher(t, f.user, "fake.trig", nil, "42")
	id := f.event(t, "fake.trig", "42", node.Values{})
	if err := f.db.Exec("DELETE FROM events WHERE id = ?", id).Error; err != nil {
		t.Fatal(err)
	}

	f.processed(t, id)

	f.wantStarted(t, id)
}

// A run that cannot be recorded fails the job, so River runs it again; the
// runs already recorded are kept and not recorded twice.
func TestAJobThatCouldNotRecordEveryRunRecordsTheRestWhenRunAgain(t *testing.T) {
	f := newFixture(t)
	first := f.watcher(t, f.user, "fake.trig", nil, "42")
	second := f.watcher(t, f.user, "fake.trig", nil, "42")
	if err := f.db.Exec(`CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'the disk is full'; END $$`).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`CREATE TRIGGER refuse BEFORE INSERT ON runs FOR EACH ROW
		WHEN (NEW.workflow_id = '` + second.ID.String() + `') EXECUTE FUNCTION refuse()`).Error; err != nil {
		t.Fatal(err)
	}
	id := f.event(t, "fake.trig", "42", node.Values{})

	if err := f.process.Work(t.Context(), job(events.ProcessArgs{EventID: id})); err == nil {
		t.Fatal("Work = nil, want the error of the run not recorded")
	}
	f.wantStarted(t, id, first.ID)

	if err := f.db.Exec("DROP TRIGGER refuse ON runs").Error; err != nil {
		t.Fatal(err)
	}
	f.processed(t, id)
	f.wantStarted(t, id, first.ID, second.ID)
}

// The worker takes the process-event job the webhook queued, then the
// run-workflow job it queued, and the run ends succeeded.
func TestTheWorkerTurnsAStoredEventIntoASucceededRun(t *testing.T) {
	f := newFixture(t)
	w := f.watcher(t, f.user, "fake.trig", nil, "42")
	id := f.event(t, "fake.trig", "42", node.Values{})
	ended := f.start(t)

	for _, e := range waitFor(t, ended, 2) {
		if e.Kind != river.EventKindJobCompleted {
			t.Errorf("job %s ended as %s, want completed", e.Job.Kind, e.Kind)
		}
	}
	var r runs.Run
	if err := f.db.Where("event_id = ? AND workflow_id = ?", id, w.ID).Take(&r).Error; err != nil {
		t.Fatal(err)
	}
	if r.Status != runs.StatusSucceeded || f.ok.calls.Load() != 1 {
		t.Errorf("run %s, reaction called %d times; want succeeded, called once", r.Status, f.ok.calls.Load())
	}
}

// errNotVisible is the refusal of a service that says the user may no longer see
// what the workflow watches.
var errNotVisible = fmt.Errorf("%w: %w", node.ErrNotWatchable, node.FieldError{Param: "source", Message: "not visible"})

// The owner's access is checked again on each event, with the owner's token,
// on what the event concerns: the subscription it came from, which a
// reinstalled App changes, and its resource.
func TestEachOwnerIsCheckedAgainWithTheirTokenOnWhatTheEventConcerns(t *testing.T) {
	f := newFixture(t)
	f.tokens[f.user] = "tok-bob"
	w := f.watcher(t, f.user, "vault.trig", nil, "42")
	id := f.event(t, "vault.trig", "42", node.Values{})

	f.processed(t, id)

	f.wantStarted(t, id, w.ID)
	want := []recheckCall{{"tok-bob", node.Watch{Subscription: "inst-2", Resource: "42"}}}
	if got := f.guarded.seen; !reflect.DeepEqual(got, want) {
		t.Errorf("Recheck calls = %+v, want %+v", got, want)
	}
}

// A user who lost access gets no run; the other workflows of the event are
// started all the same, and the job succeeds: the service answered.
func TestAnOwnerWhoLostAccessGetsNoRunAndTheOthersDo(t *testing.T) {
	f := newFixture(t)
	alice := dbtest.User(t, f.db, "alice")
	f.tokens[f.user], f.tokens[alice] = "tok-bob", "tok-alice"
	lost := f.watcher(t, alice, "vault.trig", nil, "42")
	kept := f.watcher(t, f.user, "vault.trig", nil, "42")
	f.guarded.answers["tok-alice"] = errNotVisible
	id := f.event(t, "vault.trig", "42", node.Values{})

	f.processed(t, id)

	f.wantStarted(t, id, kept.ID)
	if !strings.Contains(f.logs.String(), "workflow skipped: its user may no longer see what it watches") || !strings.Contains(f.logs.String(), "workflow_id="+lost.ID.String()) {
		t.Errorf("no log line names the skipped workflow %s:\n%s", lost.ID, f.logs.String())
	}
}

// A check the service could not answer, or an owner whose connection is
// missing, fails the job so River runs it again; the other workflows are
// started meanwhile, and are neither checked nor started again on the retry.
func TestACheckThatCouldNotBeDoneRunsTheJobAgainForThatWorkflowOnly(t *testing.T) {
	cases := map[string]func(f fixture, alice uuid.UUID){
		"the service fails":         func(f fixture, _ uuid.UUID) { f.guarded.answers["tok-alice"] = errors.New("the service answered 503") },
		"the connection is missing": func(f fixture, alice uuid.UUID) { delete(f.tokens, alice) },
	}
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			alice := dbtest.User(t, f.db, "alice")
			f.tokens[f.user], f.tokens[alice] = "tok-bob", "tok-alice"
			failing := f.watcher(t, alice, "vault.trig", nil, "42") // checked first
			other := f.watcher(t, f.user, "vault.trig", nil, "42")
			fail(f, alice)
			id := f.event(t, "vault.trig", "42", node.Values{})

			if err := f.process.Work(t.Context(), job(events.ProcessArgs{EventID: id})); err == nil {
				t.Fatal("Work = nil, want an error so River runs the job again")
			}
			f.wantStarted(t, id, other.ID)

			f.tokens[alice] = "tok-alice"
			delete(f.guarded.answers, "tok-alice")
			f.processed(t, id)
			f.wantStarted(t, id, other.ID, failing.ID)
			var bobs int
			for _, c := range f.guarded.seen {
				if c.token == "tok-bob" {
					bobs++
				}
			}
			if bobs != 1 {
				t.Errorf("the workflow already started was checked %d times, want 1", bobs)
			}
		})
	}
}

// The event names one place, so an owner of several workflows that watch it
// is checked once.
func TestAnOwnerOfSeveralWorkflowsIsCheckedOncePerEvent(t *testing.T) {
	f := newFixture(t)
	f.tokens[f.user] = "tok-bob"
	first := f.watcher(t, f.user, "vault.trig", nil, "42")
	second := f.watcher(t, f.user, "vault.trig", nil, "42")
	id := f.event(t, "vault.trig", "42", node.Values{})

	f.processed(t, id)

	f.wantStarted(t, id, first.ID, second.ID)
	if n := len(f.guarded.seen); n != 1 {
		t.Errorf("Recheck called %d times, want 1", n)
	}
}
