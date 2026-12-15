package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/maintest"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/polls"
	"github.com/EwanCz/Area/back/internal/workflows"
)

const pollKey = "a@x.y/digest"

// pollCall is what the trigger was given in one poll.
type pollCall struct {
	token  string
	watch  node.Watch
	since  time.Time
	client *http.Client
}

// polled is the trigger gmx.polled, a node.Poller: it records what each poll
// was given once it had a token, then answers answer(token).
type polled struct {
	nodetest.Fake
	calls  *[]pollCall
	answer func(token string) (node.PollResult, error)
}

var _ node.Poller = polled{}

func (polled) Watch(context.Context, node.Input) (node.Watch, error) {
	return node.Watch{}, errors.New("not called by the worker")
}

func (p polled) Poll(ctx context.Context, in node.Input, w node.Watch, since time.Time) (node.PollResult, error) {
	token, err := in.Token(ctx)
	if err != nil {
		return node.PollResult{}, err
	}
	*p.calls = append(*p.calls, pollCall{token, w, since, in.HTTP})
	return p.answer(token)
}

type pollFixture struct {
	db     *gorm.DB
	worker *pollWorker
	logs   *maintest.SyncBuffer
	tokens map[uuid.UUID]string // of the service gmx; a user without one is blocked
	calls  *[]pollCall
	answer *func(token string) (node.PollResult, error)
	client *http.Client // the shared client the worker was given
}

func newPollFixture(t *testing.T) pollFixture {
	t.Helper()
	db := dbtest.MigratedDB(t)
	calls := new([]pollCall)
	answer := new(func(token string) (node.PollResult, error))
	trigger := polled{calls: calls, answer: func(token string) (node.PollResult, error) { return (*answer)(token) }, Fake: nodetest.Fake{Def: node.Definition{
		Type: "gmx.polled", Kind: node.KindAction, Name: "polled", Description: "A trigger that exists only in tests.",
		Params: []node.Param{{Name: "query", Type: node.TypeString, Required: true}}, Keys: []string{"subject"},
		Detection: node.DetectionPolling,
	}}}
	reg, err := node.NewRegistry([]node.Service{{ID: "gmx", Name: "Gmx", Description: "d", Auth: node.AuthOAuth2}}, []node.Node{trigger})
	if err != nil {
		t.Fatal(err)
	}
	eventStore, err := events.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	pollStore, err := polls.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[uuid.UUID]string{}
	out := &maintest.SyncBuffer{}
	client := &http.Client{}
	return pollFixture{
		db: db, logs: out, tokens: tokens, calls: calls, answer: answer, client: client,
		worker: &pollWorker{
			polls: pollStore, events: eventStore, workflows: workflows.NewStore(db), registry: reg, http: client, logger: slog.New(slog.NewTextHandler(out, nil)), budget: time.Minute,
			tokens: func(_ context.Context, user uuid.UUID, service string) (string, error) {
				if token, ok := tokens[user]; ok && service == "gmx" {
					return token, nil
				}
				return "", fmt.Errorf("%s: %w", service, connections.ErrBlocked)
			},
		},
	}
}

// owner enables a workflow of a new user, holding token, on the key pollKey,
// and returns the user.
func (f pollFixture) owner(t *testing.T, name, token string) uuid.UUID {
	t.Helper()
	user := dbtest.User(t, f.db, name)
	if token != "" {
		f.tokens[user] = token
	}
	w := workflows.Workflow{UserID: user, Name: name, Definition: workflows.Definition{
		Trigger: workflows.Step{ID: "trigger", Type: "gmx.polled", Params: map[string]any{"query": "from:billing"}},
	}}
	if err := f.worker.workflows.Create(t.Context(), &w); err != nil {
		t.Fatal(err)
	}
	stored, err := f.worker.workflows.Get(t.Context(), user, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	src := &workflows.Source{Service: "gmx", Watch: node.Watch{Subscription: pollKey, Resource: "resource-of-" + name}, Polled: true}
	if _, err := f.worker.workflows.Enable(t.Context(), stored, src); err != nil {
		t.Fatal(err)
	}
	return user
}

// setSince moves the cursor of the key to d before now.
func (f pollFixture) setSince(t *testing.T, d time.Duration) time.Time {
	t.Helper()
	at := time.Now().Add(-d).Truncate(time.Microsecond)
	if err := f.db.Exec("UPDATE poll_cursors SET since = ?", at).Error; err != nil {
		t.Fatal(err)
	}
	return at
}

func (f pollFixture) since(t *testing.T) time.Time {
	t.Helper()
	at, err := f.worker.polls.Since(t.Context(), polls.Args{Service: "gmx", Subscription: pollKey})
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func (f pollFixture) poll(t *testing.T) error {
	t.Helper()
	return f.worker.Work(t.Context(), job(polls.Args{Service: "gmx", Subscription: pollKey}))
}

// stored returns how many events and process-event jobs exist.
func (f pollFixture) stored(t *testing.T) (rows, jobs int) {
	t.Helper()
	return dbtest.Count(t, f.db, "SELECT count(*) FROM events"), dbtest.Count(t, f.db, "SELECT count(*) FROM river_job WHERE kind = 'process-event'")
}

func found(ids ...string) node.PollResult {
	r := node.PollResult{Complete: true}
	for _, id := range ids {
		r.Occurrences = append(r.Occurrences, node.Occurrence{ID: id, Data: node.Values{"subject": "subject of " + id}})
	}
	return r
}

func TestAPollStoresWhatItFoundOnceAndMovesTheCursorToItsStartLessFiveMinutes(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	was := f.setSince(t, time.Hour)
	*f.answer = func(string) (node.PollResult, error) { return found("m1", "m2"), nil }

	before := time.Now()
	if err := f.poll(t); err != nil {
		t.Fatal(err)
	}
	after := time.Now()

	if len(*f.calls) != 1 || !(*f.calls)[0].since.Equal(was) || (*f.calls)[0].token != "tok-bob" {
		t.Errorf("the trigger was polled with %+v, want once, since the cursor %v, with the token of its owner", *f.calls, was)
	}
	if w := (*f.calls)[0].watch; w.Subscription != pollKey || w.Resource != "resource-of-bob" {
		t.Errorf("the trigger was given the watch %+v, want the subscription %q and the resource the workflow recorded", w, pollKey)
	}
	var got []events.Event
	if err := f.db.Order("provider_id").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ProviderID != "m1" || got[1].ProviderID != "m2" {
		t.Fatalf("events = %+v, want one per message, m1 and m2", got)
	}
	e := got[0]
	if e.Service != "gmx" || e.Subscription != pollKey || e.Resource != "resource-of-bob" || e.Type != "gmx.polled" || e.Data["subject"] != "subject of m1" {
		t.Errorf("event %+v, want service gmx, the key as subscription, the resource the owner recorded, the trigger's type and its data", e)
	}
	if _, jobs := f.stored(t); jobs != 2 {
		t.Errorf("process-event jobs = %d, want 2", jobs)
	}
	// Five minutes behind the start of the poll (written as a number: the
	// requirement, not the constant the code reads).
	if since := f.since(t); since.Before(before.Add(-5*time.Minute).Truncate(time.Microsecond)) || since.After(after.Add(-5*time.Minute)) {
		t.Errorf("cursor = %v, want the start of the poll (between %v and %v) less 5 minutes", since, before, after)
	}
}

func TestAPollCallsTheTriggerWithTheSharedHTTPClientOfTheWorker(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	*f.answer = func(string) (node.PollResult, error) { return found("m1"), nil }

	if err := f.poll(t); err != nil {
		t.Fatal(err)
	}

	if len(*f.calls) != 1 || (*f.calls)[0].client != f.client {
		t.Errorf("the trigger was polled with the client %p, want the client of the worker, %p", (*f.calls)[0].client, f.client)
	}
}

func TestTwoPollsOfTheSameEmailsStoreThemOnce(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	f.setSince(t, time.Hour)
	*f.answer = func(string) (node.PollResult, error) { return found("m1", "m2"), nil }

	for range 2 {
		if err := f.poll(t); err != nil {
			t.Fatal(err)
		}
	}
	if rows, jobs := f.stored(t); rows != 2 || jobs != 2 {
		t.Errorf("events and jobs after two polls of the same emails = %d and %d, want 2 and 2", rows, jobs)
	}
}

func TestAPollThatFoundNothingStillMovesTheCursor(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	was := f.setSince(t, time.Hour)
	*f.answer = func(string) (node.PollResult, error) { return found(), nil }

	if err := f.poll(t); err != nil {
		t.Fatal(err)
	}
	if rows, _ := f.stored(t); rows != 0 {
		t.Errorf("events = %d, want none", rows)
	}
	if since := f.since(t); !since.After(was) {
		t.Errorf("cursor = %v, want it moved past %v", since, was)
	}
}

func TestAPollStoppedAtItsBoundStoresWhatItReadAndKeepsTheCursor(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	was := f.setSince(t, time.Hour)
	*f.answer = func(string) (node.PollResult, error) {
		r := found("m1")
		r.Complete = false
		return r, nil
	}

	if err := f.poll(t); err != nil {
		t.Fatal(err)
	}
	if rows, _ := f.stored(t); rows != 1 {
		t.Errorf("events = %d, want the one it read", rows)
	}
	if since := f.since(t); !since.Equal(was) {
		t.Errorf("cursor = %v, want it left at %v: what was not read cannot be told from what was", since, was)
	}
	if !strings.Contains(f.logs.String(), "the cursor stays") {
		t.Errorf("no warning logged:\n%s", f.logs.String())
	}
}

func TestAPollThatFailsStoresNothingAndKeepsTheCursor(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	was := f.setSince(t, time.Hour)
	*f.answer = func(string) (node.PollResult, error) { return found("m1"), errors.New("gmail answered 503") }

	if err := f.poll(t); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("Work = %v, want the error of the service", err)
	}
	if rows, _ := f.stored(t); rows != 0 {
		t.Errorf("events = %d, want none", rows)
	}
	if since := f.since(t); !since.Equal(was) {
		t.Errorf("cursor = %v, want it left at %v", since, was)
	}
}

func TestAnOwnerWhoseConnectionIsBrokenIsPassedOverForTheNextOne(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "broken", "")
	f.owner(t, "second", "tok-second")
	f.setSince(t, time.Hour)
	*f.answer = func(string) (node.PollResult, error) { return found("m1"), nil }

	if err := f.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(*f.calls) != 1 || (*f.calls)[0].token != "tok-second" {
		t.Errorf("polls = %+v, want one, with the token of the second owner", *f.calls)
	}
	if rows, _ := f.stored(t); rows != 1 {
		t.Errorf("events = %d, want 1", rows)
	}
}

func TestAnOwnerWhoseTokenReachesAnotherAccountIsPassedOverAndNothingIsStoredWhenAllAre(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "first", "tok-first")
	f.owner(t, "second", "tok-second")
	was := f.setSince(t, time.Hour)
	*f.answer = func(token string) (node.PollResult, error) {
		if token == "tok-first" {
			return node.PollResult{}, fmt.Errorf("gmail: %w", node.ErrWatchChanged)
		}
		return found("m1"), nil
	}
	if err := f.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(*f.calls) != 2 {
		t.Fatalf("polls = %+v, want both owners tried, the first then the second", *f.calls)
	}
	if rows, _ := f.stored(t); rows != 1 {
		t.Errorf("events = %d, want the one the second owner's account holds", rows)
	}

	*f.answer = func(string) (node.PollResult, error) {
		return node.PollResult{}, fmt.Errorf("gmail: %w", node.ErrWatchChanged)
	}
	f.setSince(t, time.Hour)
	if err := f.poll(t); err != nil {
		t.Fatalf("Work with every account changed = %v, want nil: the stop is not an error of the job", err)
	}
	if since := f.since(t); since.After(was.Add(time.Minute)) {
		t.Errorf("cursor = %v after a poll nobody could make, want it left in place", since)
	}
}

func TestAPollOfAKeyNothingWatchesAnyMoreCallsNothing(t *testing.T) {
	f := newPollFixture(t)
	*f.answer = func(string) (node.PollResult, error) { return found("m1"), nil }

	if err := f.poll(t); err != nil {
		t.Fatalf("Work = %v, want nil", err)
	}
	if len(*f.calls) != 0 {
		t.Errorf("the service was called %d times for a key nothing watches", len(*f.calls))
	}
}

func TestWhatAPollFoundIsNeverLogged(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	f.setSince(t, time.Hour)
	*f.answer = func(string) (node.PollResult, error) {
		r := found("m1")
		r.Occurrences[0].Data["subject"] = secret
		return r, nil
	}
	if err := f.poll(t); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.logs.String(), secret) || strings.Contains(f.logs.String(), "tok-bob") {
		t.Errorf("a third party's text or a token was logged:\n%s", f.logs.String())
	}
}

// A poll that spent all its reading budget still stores what it read: the
// write is not part of the budget. The trigger answers 150 ms after the 100 ms
// budget ended, and ignores its context as a call that returns late does.
func TestAPollThatSpentItsReadingBudgetStillStoresWhatItRead(t *testing.T) {
	f := newPollFixture(t)
	f.owner(t, "bob", "tok-bob")
	f.setSince(t, time.Hour)
	f.worker.budget = 100 * time.Millisecond
	*f.answer = func(string) (node.PollResult, error) {
		time.Sleep(150 * time.Millisecond)
		return found("m1"), nil
	}
	if err := f.poll(t); err != nil {
		t.Fatalf("poll = %v, want its events stored whatever the time its reading took", err)
	}
	if events, jobs := f.stored(t); events != 1 || jobs != 1 {
		t.Errorf("stored %d events and %d jobs, want 1 and 1", events, jobs)
	}
}
