package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// recorder is a Replay.Record that keeps what it was handed, and what the
// reactions had been called when it was.
type recorder struct {
	got   []string // "<position>:<step id>"
	steps []StepResult
	err   map[string]error // by step id: the error Record answers
	spies []*spy           // their calls are read at each Record
	calls []int            // total calls of spies at each Record
}

func (rec *recorder) record(_ context.Context, position int, st StepResult) error {
	if err := rec.err[st.ID]; err != nil {
		return err
	}
	rec.got = append(rec.got, fmt.Sprintf("%d:%s", position, st.ID))
	rec.steps = append(rec.steps, st)
	total := 0
	for _, s := range rec.spies {
		total += s.calls
	}
	rec.calls = append(rec.calls, total)
	return nil
}

// chain is trigger → n1 (fake.a) → n2 (fake.b) → cond → then n3 (fake.c) / else n4 (fake.d).
func chain() workflows.Definition {
	return workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a"), step("n2", "fake.b")},
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n3", "fake.c")}, Else: []workflows.Step{step("n4", "fake.d")}},
	}
}

func done(id, typ string, keys node.Values) StepResult {
	return StepResult{ID: id, Type: typ, Keys: keys}
}

func TestEachStepIsRecordedAsSoonAsItEndsAtItsPosition(t *testing.T) {
	a, b, c, d, cond := reaction("a"), reaction("b"), reaction("c"), reaction("d"), condition(true)
	rec := &recorder{spies: []*spy{a, b, cond, c, d}}
	e := &Engine{Registry: registry(t, trigger(), a, b, c, d, cond)}

	res := e.Resume(context.Background(), bob, chain(), node.Values{"k": "v"}, Replay{Record: rec.record})

	if res.Status != StatusSucceeded {
		t.Fatalf("got %+v", res)
	}
	want := []string{"0:trigger", "1:n1", "2:n2", "3:cond", "4:n3"}
	if !slices.Equal(rec.got, want) {
		t.Fatalf("recorded %v, want %v", rec.got, want)
	}
	// Each step is recorded before the next node is called: at the record of
	// the trigger no node ran, at the record of n1 one node ran, and so on.
	if !slices.Equal(rec.calls, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("nodes called at each record %v, want [0 1 2 3 4]", rec.calls)
	}
	if rec.steps[0].Keys["k"] != "v" || rec.steps[3].Keys[node.ResultKey] != true {
		t.Fatalf("recorded steps %+v, want the trigger's keys and the condition's result", rec.steps)
	}
}

func TestAResumedRunDoesNotCallTheStepsAlreadyDone(t *testing.T) {
	a, b, c, d, cond := reaction("a"), reaction("b"), reaction("c"), reaction("d"), condition(true)
	rec := &recorder{}
	e := &Engine{Registry: registry(t, trigger(), a, b, c, d, cond)}
	// The first attempt was killed between n1 and n2.
	prior := []StepResult{done("n1", "fake.a", node.Values{"id": "first"}), done("trigger", "fake.trig", node.Values{})}

	res := e.Resume(context.Background(), bob, chain(), node.Values{}, Replay{Done: prior, Record: rec.record})

	if res.Status != StatusSucceeded || res.Branch != BranchThen {
		t.Fatalf("got %+v", res)
	}
	if a.calls != 0 || b.calls != 1 || cond.calls != 1 || c.calls != 1 {
		t.Fatalf("calls n1 %d, n2 %d, cond %d, n3 %d; want 0, 1, 1, 1", a.calls, b.calls, cond.calls, c.calls)
	}
	// The positions are those a first attempt gives, and only the new steps
	// are recorded.
	if want := []string{"2:n2", "3:cond", "4:n3"}; !slices.Equal(rec.got, want) {
		t.Fatalf("recorded %v, want %v", rec.got, want)
	}
	if !slices.Equal(ids(res), []string{"trigger", "n1", "n2", "cond", "n3"}) || res.Steps[1].Keys["id"] != "first" {
		t.Fatalf("steps %+v, want n1 as it was recorded", res.Steps)
	}
}

func TestAResumedRunKeepsTheRecordedBranch(t *testing.T) {
	a, b, c, d, cond := reaction("a"), reaction("b"), reaction("c"), reaction("d"), condition(true)
	e := &Engine{Registry: registry(t, trigger(), a, b, c, d, cond)}
	// The condition answered false before the kill; it would answer true now.
	prior := []StepResult{
		done("trigger", "fake.trig", node.Values{}), done("n1", "fake.a", node.Values{}), done("n2", "fake.b", node.Values{}),
		done("cond", "fake.cond", node.Values{node.ResultKey: false}),
	}

	res := e.Resume(context.Background(), bob, chain(), node.Values{}, Replay{Done: prior})

	if res.Status != StatusSucceeded || res.Branch != BranchElse {
		t.Fatalf("got %+v, want the else branch the condition chose first", res)
	}
	if cond.calls != 0 || c.calls != 0 || d.calls != 1 {
		t.Fatalf("calls cond %d, then %d, else %d; want 0, 0, 1", cond.calls, c.calls, d.calls)
	}
}

func TestAConditionCutBeforeItWasRecordedIsEvaluatedAgain(t *testing.T) {
	a, b, c, d, cond := reaction("a"), reaction("b"), reaction("c"), reaction("d"), condition(false)
	e := &Engine{Registry: registry(t, trigger(), a, b, c, d, cond)}
	prior := []StepResult{done("trigger", "fake.trig", node.Values{}), done("n1", "fake.a", node.Values{}), done("n2", "fake.b", node.Values{})}

	res := e.Resume(context.Background(), bob, chain(), node.Values{}, Replay{Done: prior})

	if res.Status != StatusSucceeded || res.Branch != BranchElse {
		t.Fatalf("got %+v", res)
	}
	if a.calls != 0 || b.calls != 0 || cond.calls != 1 || d.calls != 1 {
		t.Fatalf("calls n1 %d, n2 %d, cond %d, else %d; want 0, 0, 1, 1", a.calls, b.calls, cond.calls, d.calls)
	}
}

func TestAResumedRunEndsOnARecordedFailedStepWithoutCallingIt(t *testing.T) {
	a, b, c, d, cond := reaction("a"), reaction("b"), reaction("c"), reaction("d"), condition(true)
	e := &Engine{Registry: registry(t, trigger(), a, b, c, d, cond)}
	// n1 failed and was recorded, then the worker died before the run ended.
	prior := []StepResult{done("trigger", "fake.trig", node.Values{}), {ID: "n1", Type: "fake.a", Err: errBoom}}

	res := e.Resume(context.Background(), bob, chain(), node.Values{}, Replay{Done: prior})

	if res.Status != StatusFailed || !errors.Is(res.Err, errBoom) || res.Err.Error() != `step "n1": boom` {
		t.Fatalf("got %+v, want failed with n1's recorded error", res)
	}
	if a.calls != 0 || b.calls != 0 {
		t.Fatalf("calls n1 %d, n2 %d; want 0, 0: n1 may have acted before failing", a.calls, b.calls)
	}
}

func TestAResumedRunWhoseStepsAreAllDoneCallsNoNode(t *testing.T) {
	a, b, c, d, cond := reaction("a"), reaction("b"), reaction("c"), reaction("d"), condition(false)
	rec := &recorder{}
	e := &Engine{Registry: registry(t, trigger(), a, b, c, d, cond)}
	prior := []StepResult{
		done("trigger", "fake.trig", node.Values{}), done("n1", "fake.a", node.Values{}), done("n2", "fake.b", node.Values{}),
		done("cond", "fake.cond", node.Values{node.ResultKey: true}), done("n3", "fake.c", node.Values{}),
	}

	res := e.Resume(context.Background(), bob, chain(), node.Values{}, Replay{Done: prior, Record: rec.record})

	if res.Status != StatusSucceeded || res.Branch != BranchThen || len(res.Steps) != 5 {
		t.Fatalf("got %+v", res)
	}
	if n := a.calls + b.calls + c.calls + d.calls + cond.calls; n != 0 || len(rec.got) != 0 {
		t.Fatalf("%d nodes called, %v recorded; want none", n, rec.got)
	}
}

func TestAStepThatCannotBeRecordedEndsTheRunBeforeTheNext(t *testing.T) {
	a, b := reaction("a"), reaction("b")
	errDown := errors.New("database down")
	rec := &recorder{err: map[string]error{"n1": errDown}}
	e := &Engine{Registry: registry(t, trigger(), a, b)}

	res := e.Resume(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a"), step("n2", "fake.b")},
	}, node.Values{}, Replay{Record: rec.record})

	if res.Status != StatusFailed || !errors.Is(res.Err, ErrNotRecorded) || !errors.Is(res.Err, errDown) {
		t.Fatalf("got %+v, want failed with ErrNotRecorded", res)
	}
	if a.calls != 1 || b.calls != 0 {
		t.Fatalf("calls n1 %d, n2 %d; want 1, 0", a.calls, b.calls)
	}
}

func TestATriggerThatCannotBeRecordedRunsNoNode(t *testing.T) {
	a := reaction("a")
	rec := &recorder{err: map[string]error{"trigger": errBoom}}
	e := &Engine{Registry: registry(t, trigger(), a)}

	res := e.Resume(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a")},
	}, node.Values{}, Replay{Record: rec.record})

	if res.Status != StatusFailed || !errors.Is(res.Err, ErrNotRecorded) || a.calls != 0 {
		t.Fatalf("got %+v, calls %d", res, a.calls)
	}
}

func TestANodeCutByTheCancelledContextIsNotRecorded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	a, b := reaction("a"), reaction("b")
	b.onCall, b.err = cancel, context.Canceled // the stop came during n2's call
	rec := &recorder{}
	e := &Engine{Registry: registry(t, trigger(), a, b)}

	res := e.Resume(ctx, bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a"), step("n2", "fake.b")},
	}, node.Values{}, Replay{Record: rec.record})

	if res.Status != StatusFailed || !errors.Is(res.Err, context.Canceled) {
		t.Fatalf("got %+v", res)
	}
	if want := []string{"0:trigger", "1:n1"}; !slices.Equal(rec.got, want) {
		t.Fatalf("recorded %v, want %v: n2 was cut, not failed", rec.got, want)
	}
}

func TestAFailedNodeIsRecordedFailed(t *testing.T) {
	a := reaction("a")
	a.err = errBoom
	rec := &recorder{}
	e := &Engine{Registry: registry(t, trigger(), a)}

	e.Resume(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a")},
	}, node.Values{}, Replay{Record: rec.record})

	if len(rec.steps) != 2 || !errors.Is(rec.steps[1].Err, errBoom) || rec.steps[1].Keys != nil {
		t.Fatalf("recorded %+v, want n1 failed without keys", rec.steps)
	}
}

func TestAConditionWithoutABooleanIsRecordedFailed(t *testing.T) {
	cond, a := condition("true"), reaction("a")
	rec := &recorder{}
	e := &Engine{Registry: registry(t, trigger(), cond, a)}

	e.Resume(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"), Then: []workflows.Step{step("n1", "fake.a")}},
	}, node.Values{}, Replay{Record: rec.record})

	if len(rec.steps) != 2 || !errors.Is(rec.steps[1].Err, ErrConditionResult) || rec.steps[1].Keys != nil {
		t.Fatalf("recorded %+v, want cond failed with ErrConditionResult", rec.steps)
	}
}
