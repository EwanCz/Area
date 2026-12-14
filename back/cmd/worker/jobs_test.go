package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/maintest"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/queue"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// counting is a reaction that counts its calls, logs through the logger the
// engine hands it, calls during when set, and fails like a partner when err
// is set. With cut, it answers the error of its context, as an HTTP call cut
// by a cancel does.
type counting struct {
	nodetest.Fake
	err    error
	during func()
	cut    bool
	calls  atomic.Int32
}

func (c *counting) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	c.calls.Add(1)
	in.Logger.Info("reaction called")
	if c.during != nil {
		c.during()
	}
	if c.err != nil {
		return nil, c.err
	}
	if c.cut && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return node.Values{"id": "x"}, nil
}

// hanging is a reaction that calls the partner at url with the client of its
// input, as a connector does, and names its service in the error it returns.
type hanging struct {
	nodetest.Fake
	url string
}

func (h *hanging) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.url, nil)
	if err != nil {
		return nil, err
	}
	res, err := in.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fake: %w", httpclient.Explain(ctx, in.HTTP, err))
	}
	_ = res.Body.Close()
	return node.Values{"id": "x"}, nil
}

type fixture struct {
	url      string
	db       *gorm.DB
	worker   *executeWorker
	process  *processWorker
	logs     *maintest.SyncBuffer
	ok       *counting
	broken   *counting
	stopping *counting
	guarded  *guarded
	hanging  *hanging
	tokens   map[uuid.UUID]string // the token of each user connected to vault
	user     uuid.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	db, err := database.OpenMigrated(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbtest.Close(db) })
	store, err := runs.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ok := &counting{Fake: nodetest.Reaction("ok")}
	broken := &counting{Fake: nodetest.Reaction("broken"), err: errors.New("the partner answered 500")}
	stopping := &counting{Fake: nodetest.Reaction("stopping")}
	trig := nodetest.Reaction("trig")
	trig.Def.Kind, trig.Def.Detection, trig.Def.Params = node.KindAction, node.DetectionPolling, nil
	picky := labelled{trig}
	picky.Def.Type, picky.Def.Params = "fake.picky", []node.Param{{Name: "label", Type: node.TypeString}}
	hanging := &hanging{Fake: nodetest.Reaction("hanging")}
	guard := &guarded{Fake: trig, answers: map[string]error{}}
	guard.Def.Type = "vault.trig"
	reg, err := node.NewRegistry([]node.Service{
		{ID: "fake", Name: "Fake", Description: "d", Auth: node.AuthNone},
		{ID: "vault", Name: "Vault", Description: "d", Auth: node.AuthOAuth2},
	}, []node.Node{trig, picky, guard, ok, broken, stopping, hanging})
	if err != nil {
		t.Fatal(err)
	}
	eventStore, err := events.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	out := &maintest.SyncBuffer{}
	logger := slog.New(slog.NewTextHandler(out, nil))
	wfs := workflows.NewStore(db)
	tokens := map[uuid.UUID]string{}
	tokenOf := func(_ context.Context, user uuid.UUID, service string) (string, error) {
		if token, ok := tokens[user]; ok && service == "vault" {
			return token, nil
		}
		return "", fmt.Errorf("%s: %w", service, connections.ErrBlocked) // as connections.Tokens answers
	}
	client := httpclient.New(httpclient.Defaults)
	return fixture{
		url: url, db: db, logs: out, ok: ok, broken: broken, stopping: stopping, guarded: guard, hanging: hanging, tokens: tokens,
		user:    dbtest.User(t, db, "bob"),
		worker:  &executeWorker{runs: store, workflows: wfs, engine: &engine.Engine{Registry: reg, HTTP: client}, logger: logger},
		process: &processWorker{events: eventStore, workflows: wfs, runs: store, registry: reg, tokens: tokenOf, http: client, logger: logger},
	}
}

// newWorker is the run-workflow handler over db with the given reactions, and
// a trigger that starts every workflow of the tests.
func newWorker(db *gorm.DB, logger *slog.Logger, reactions ...node.Node) (*executeWorker, error) {
	trig := nodetest.Reaction("trig")
	trig.Def.Kind, trig.Def.Detection, trig.Def.Params = node.KindAction, node.DetectionPolling, nil
	reg, err := node.NewRegistry([]node.Service{{ID: "fake", Name: "Fake", Description: "d", Auth: node.AuthNone}}, append([]node.Node{trig}, reactions...))
	if err != nil {
		return nil, err
	}
	store, err := runs.NewStore(db)
	if err != nil {
		return nil, err
	}
	return &executeWorker{runs: store, workflows: workflows.NewStore(db), engine: &engine.Engine{Registry: reg}, logger: logger}, nil
}

// queue records a queued run of a new workflow whose reactions are types,
// node_1 first.
func (f fixture) queue(t *testing.T, types ...string) uuid.UUID {
	t.Helper()
	w := f.workflow(t, f.user, "fake.trig", nil, types...)
	r, _, err := f.worker.runs.Create(t.Context(), w, nil, node.Values{})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// workflow creates an enabled workflow of user whose trigger has the type
// trigger and params, followed by a reaction of each of types, node_1 first,
// and returns it as stored.
func (f fixture) workflow(t *testing.T, user uuid.UUID, trigger string, params map[string]any, types ...string) workflows.Workflow {
	t.Helper()
	reactions := make([]workflows.Step, len(types))
	for i, typ := range types {
		reactions[i] = workflows.Step{ID: fmt.Sprintf("node_%d", i+1), Type: typ, Params: map[string]any{"to": "a"}}
	}
	w := workflows.Workflow{UserID: user, Name: "w", Enabled: true, Definition: workflows.Definition{
		Trigger:   workflows.Step{ID: "trigger", Type: trigger, Params: params},
		Reactions: reactions,
	}}
	if err := f.worker.workflows.Create(t.Context(), &w); err != nil {
		t.Fatal(err)
	}
	// As stored: Enable compares updated_at, which the database keeps in
	// microseconds and Create filled in nanoseconds.
	stored, err := f.worker.workflows.Get(t.Context(), user, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

// start runs a River client with the default concurrency, as startWith.
func (f fixture) start(t *testing.T) <-chan *river.Event {
	t.Helper()
	return f.startWith(t, defaultConcurrency)
}

// startWith runs a River client that executes concurrency jobs at once, with
// the worker, until the end of the test and returns the jobs it completes or
// fails for good.
func (f fixture) startWith(t *testing.T, concurrency int) <-chan *river.Event {
	t.Helper()
	workers := river.NewWorkers()
	river.AddWorker(workers, f.worker)
	river.AddWorker(workers, f.process)
	client, pool, err := newQueue(t.Context(), f.url, workers, defaultTimeouts, concurrency)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ended, unsubscribe := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	t.Cleanup(unsubscribe)
	if err := client.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Stop(context.Background()) })
	return ended
}

func waitFor(t *testing.T, ended <-chan *river.Event, n int) []*river.Event {
	t.Helper()
	var got []*river.Event
	timeout := time.After(10 * time.Second)
	for len(got) < n {
		select {
		case e := <-ended:
			got = append(got, e)
		case <-timeout:
			t.Fatalf("%d of %d jobs ended", len(got), n)
		}
	}
	return got
}

// job is the first attempt of a job of args, as River hands it to Work.
func job[T river.JobArgs](args T) *river.Job[T] {
	return &river.Job[T]{JobRow: &rivertype.JobRow{ID: 1, Attempt: 1}, Args: args}
}

func (f fixture) run(t *testing.T, id uuid.UUID) runs.Run {
	t.Helper()
	r, err := f.worker.runs.Get(t.Context(), f.user, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTheWorkerExecutesAQueuedRunUntilItSucceeds(t *testing.T) {
	f := newFixture(t)
	id := f.queue(t, "fake.ok")
	ended := f.start(t)

	e := waitFor(t, ended, 1)[0]
	if e.Kind != river.EventKindJobCompleted {
		t.Fatalf("job ended as %s, want completed", e.Kind)
	}
	r := f.run(t, id)
	if r.Status != runs.StatusSucceeded || r.Error != nil || len(r.Steps) != 2 || f.ok.calls.Load() != 1 {
		t.Fatalf("run %s err %v, %d steps, reaction called %d times", r.Status, r.Error, len(r.Steps), f.ok.calls.Load())
	}
}

func TestEveryLogLineOfARunCarriesItsID(t *testing.T) {
	f := newFixture(t)
	id := f.queue(t, "fake.ok")
	ended := f.start(t)
	waitFor(t, ended, 1)

	lines := strings.Split(strings.TrimSpace(f.logs.String()), "\n")
	want := "run_id=" + id.String()
	var fromTheNode bool
	for _, l := range lines {
		if !strings.Contains(l, want) {
			t.Errorf("log line without %s: %s", want, l)
		}
		fromTheNode = fromTheNode || strings.Contains(l, "reaction called")
	}
	if !fromTheNode {
		t.Errorf("the reaction's own log line is missing:\n%s", strings.Join(lines, "\n"))
	}
}

func TestAFailingNodeFailsItsRunAndTheNextJobStillRuns(t *testing.T) {
	f := newFixture(t)
	bad, good := f.queue(t, "fake.broken"), f.queue(t, "fake.ok")
	ended := f.start(t)

	for _, e := range waitFor(t, ended, 2) {
		if e.Kind != river.EventKindJobCompleted || e.Job.Attempt != 1 {
			t.Errorf("job %d ended as %s at attempt %d: a failed run must complete its job, not retry it", e.Job.ID, e.Kind, e.Job.Attempt)
		}
	}
	if r := f.run(t, bad); r.Status != runs.StatusFailed || r.Error == nil || *r.Error != `step "node_1": the partner answered 500` {
		t.Errorf("failing run: %s, error %v", r.Status, r.Error)
	}
	if r := f.run(t, good); r.Status != runs.StatusSucceeded {
		t.Errorf("next run: %s, want succeeded", r.Status)
	}
	if f.broken.calls.Load() != 1 {
		t.Errorf("failing reaction called %d times, want 1", f.broken.calls.Load())
	}
}

// A partner that never answers must cost a run, not a worker: the run fails
// after the request limit, naming it, and the next job runs.
func TestANodeThatTimesOutFailsItsRunNamingTheLimitAndTheNextJobStillRuns(t *testing.T) {
	f := newFixture(t)
	release := make(chan struct{})
	partner := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(partner.Close)
	t.Cleanup(func() { close(release) }) // before partner.Close, which waits for the handler
	f.hanging.url = partner.URL
	f.worker.engine.HTTP = httpclient.New(httpclient.Limits{Connect: time.Second, Request: 200 * time.Millisecond})
	slow, next := f.queue(t, "fake.hanging"), f.queue(t, "fake.ok")
	start := time.Now()
	ended := f.start(t)

	for _, e := range waitFor(t, ended, 2) {
		if e.Kind != river.EventKindJobCompleted || e.Job.Attempt != 1 {
			t.Errorf("job %d ended as %s at attempt %d: a failed run must complete its job, not retry it", e.Job.ID, e.Kind, e.Job.Attempt)
		}
	}
	const want = `step "node_1": fake: no complete answer within 200ms (HTTP_REQUEST_TIMEOUT)`
	if r := f.run(t, slow); r.Status != runs.StatusFailed || r.Error == nil || *r.Error != want {
		t.Errorf("hanging run: %s, error %q; want failed with %q", r.Status, deref(r.Error), want)
	}
	if r := f.run(t, next); r.Status != runs.StatusSucceeded {
		t.Errorf("next run: %s, want succeeded", r.Status)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s, want the limit of 200 ms, not the 5 min of the job", took)
	}
}

func TestAJobOfAnEndedOrUnknownRunDoesNothing(t *testing.T) {
	f := newFixture(t)
	id := f.queue(t, "fake.ok")
	if err := f.worker.Work(t.Context(), job(runs.ExecuteArgs{RunID: id})); err != nil {
		t.Fatal(err)
	}
	if err := f.worker.Work(t.Context(), job(runs.ExecuteArgs{RunID: id})); err != nil {
		t.Fatalf("second job of an ended run: %v", err)
	}
	if f.ok.calls.Load() != 1 {
		t.Fatalf("reaction called %d times, want 1", f.ok.calls.Load())
	}
	if err := f.worker.Work(t.Context(), job(runs.ExecuteArgs{RunID: uuid.New()})); err != nil {
		t.Fatalf("job of an unknown run: %v", err)
	}
}

// laterKind is a job no worker of this version handles.
type laterKind struct{}

func (laterKind) Kind() string { return "a-later-kind" }

// A job of a kind this worker has no worker for stays for the version that
// will: River would otherwise fail it as unknown.
func TestAJobOfAnotherKindWaitsForItsWorker(t *testing.T) {
	f := newFixture(t)
	inserter, err := queue.NewInserter(f.db)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Transaction(func(tx *gorm.DB) error { return inserter.InsertTx(t.Context(), tx, laterKind{}) }); err != nil {
		t.Fatal(err)
	}
	id := f.queue(t, "fake.ok")
	ended := f.start(t)
	waitFor(t, ended, 1)
	if f.run(t, id).Status != runs.StatusSucceeded {
		t.Fatal("run not executed")
	}
	if n := dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'a-later-kind' AND state = 'available' AND attempt = 0"); n != 1 {
		t.Fatalf("%d jobs of the later kind left untouched, want 1", n)
	}
}
