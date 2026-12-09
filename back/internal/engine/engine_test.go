package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// spy counts its calls and records what its last call received.
type spy struct {
	def      node.Definition
	out      node.Values
	err      error // returned together with out
	calls    int
	params   node.Values
	hadToken bool
	token    func(ctx context.Context) (string, error)
}

func (s *spy) Definition() node.Definition            { return s.def }
func (s *spy) Validate(node.Values) []node.FieldError { return nil }
func (s *spy) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	s.calls++
	s.params = in.Params
	s.hadToken = in.Token != nil
	s.token = in.Token
	return s.out, s.err
}

var errBoom = errors.New("boom")

func def(typ string, kind node.Kind) node.Definition {
	return node.Definition{Type: typ, Kind: kind, Name: typ, Description: typ}
}

func reaction(name string) *spy {
	return &spy{def: def("fake."+name, node.KindReaction), out: node.Values{"id": "x"}}
}

func condition(result any) *spy {
	s := &spy{def: def("fake.cond", node.KindCondition)}
	s.def.Keys = []string{node.ResultKey}
	if result != nil {
		s.out = node.Values{node.ResultKey: result}
	} else {
		s.out = node.Values{}
	}
	return s
}

func trigger() nodetest.Fake {
	d := def("fake.trig", node.KindAction)
	d.Detection = node.DetectionPolling
	return nodetest.Fake{Def: d}
}

func registry(t *testing.T, nodes ...node.Node) *node.Registry {
	t.Helper()
	r, err := node.NewRegistry([]node.Service{
		{ID: "fake", Name: "Fake", Description: "d", Auth: node.AuthNone},
		{ID: "secure", Name: "Secure", Description: "d", Auth: node.AuthOAuth2},
	}, nodes)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func step(id, typ string) workflows.Step {
	return workflows.Step{ID: id, Type: typ, Params: map[string]any{"to": "a"}}
}

func ids(r Result) []string {
	var out []string
	for _, s := range r.Steps {
		out = append(out, s.ID)
	}
	return out
}

func equalIDs(got, want []string) bool { return strings.Join(got, ",") == strings.Join(want, ",") }

func TestThenBranchTaken(t *testing.T) {
	c, a, b := condition(true), reaction("a"), reaction("b")
	r := registry(t, trigger(), c, a, b)
	e := &Engine{Registry: r}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n1", "fake.a")}, Else: []workflows.Step{step("n2", "fake.b")}},
	}, node.Values{})
	if res.Status != StatusSucceeded || res.Branch != BranchThen || res.Err != nil {
		t.Fatalf("got %+v", res)
	}
	if a.calls != 1 || b.calls != 0 {
		t.Fatalf("then calls %d, else calls %d", a.calls, b.calls)
	}
	if !equalIDs(ids(res), []string{"trigger", "cond", "n1"}) {
		t.Fatalf("steps %v", ids(res))
	}
}

func TestElseBranchTaken(t *testing.T) {
	c, a, b := condition(false), reaction("a"), reaction("b")
	e := &Engine{Registry: registry(t, trigger(), c, a, b)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n1", "fake.a")}, Else: []workflows.Step{step("n2", "fake.b")}},
	}, node.Values{})
	if res.Status != StatusSucceeded || res.Branch != BranchElse {
		t.Fatalf("got %+v", res)
	}
	if a.calls != 0 || b.calls != 1 {
		t.Fatalf("then calls %d, else calls %d", a.calls, b.calls)
	}
}

func TestBothBranchesNonEmptyRunOnlyChosenInOrder(t *testing.T) {
	c, a, b, d := condition(false), reaction("a"), reaction("b"), reaction("d")
	e := &Engine{Registry: registry(t, trigger(), c, a, b, d)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n1", "fake.a")},
			Else: []workflows.Step{step("n2", "fake.b"), step("n3", "fake.d")}},
	}, node.Values{})
	if !equalIDs(ids(res), []string{"trigger", "cond", "n2", "n3"}) || a.calls != 0 {
		t.Fatalf("steps %v, then calls %d", ids(res), a.calls)
	}
}

func TestConditionWithEmptyChosenBranch(t *testing.T) {
	c, a := condition(false), reaction("a")
	e := &Engine{Registry: registry(t, trigger(), c, a)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n1", "fake.a")}},
	}, node.Values{})
	if res.Status != StatusSucceeded || res.Branch != BranchElse {
		t.Fatalf("got %+v", res)
	}
	if !equalIDs(ids(res), []string{"trigger", "cond"}) || a.calls != 0 {
		t.Fatalf("steps %v", ids(res))
	}
}

func TestSecondNodeFailsThirdNeverRuns(t *testing.T) {
	a, b, c := reaction("a"), reaction("b"), reaction("c")
	b.err = errBoom
	e := &Engine{Registry: registry(t, trigger(), a, b, c)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a"), step("n2", "fake.b"), step("n3", "fake.c")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, errBoom) {
		t.Fatalf("got %+v", res)
	}
	if c.calls != 0 || !equalIDs(ids(res), []string{"trigger", "n1", "n2"}) {
		t.Fatalf("steps %v, third calls %d", ids(res), c.calls)
	}
	last := res.Steps[len(res.Steps)-1]
	if !errors.Is(last.Err, errBoom) {
		t.Fatalf("failing step Err = %v", last.Err)
	}
}

func TestFailedNodePartialValuesAreNotPublished(t *testing.T) {
	a := reaction("a")
	a.out = node.Values{"id": "partial"}
	a.err = errBoom
	e := &Engine{Registry: registry(t, trigger(), a)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a")},
	}, node.Values{})
	if res.Steps[1].Keys != nil {
		t.Fatalf("partial keys published: %v", res.Steps[1].Keys)
	}
}

func TestConditionFailsNoBranch(t *testing.T) {
	c, a := condition(true), reaction("a")
	c.err = errBoom
	e := &Engine{Registry: registry(t, trigger(), c, a)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n1", "fake.a")}, Else: []workflows.Step{step("n2", "fake.a")}},
	}, node.Values{})
	if res.Status != StatusFailed || res.Branch != BranchNone || !errors.Is(res.Err, errBoom) || a.calls != 0 {
		t.Fatalf("got %+v, calls %d", res, a.calls)
	}
}

func TestConditionResultMissingOrNotBool(t *testing.T) {
	for name, result := range map[string]any{"absent": nil, "string": "true", "number": 1.0} {
		t.Run(name, func(t *testing.T) {
			c, a := condition(result), reaction("a")
			e := &Engine{Registry: registry(t, trigger(), c, a)}
			res := e.Run(context.Background(), workflows.Definition{
				Trigger: step("trigger", "fake.trig"),
				Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
					Then: []workflows.Step{step("n1", "fake.a")}, Else: []workflows.Step{step("n2", "fake.a")}},
			}, node.Values{})
			if res.Status != StatusFailed || res.Err == nil || res.Branch != BranchNone || a.calls != 0 {
				t.Fatalf("got %+v, calls %d", res, a.calls)
			}
		})
	}
}

func TestNoReactionNoCondition(t *testing.T) {
	e := &Engine{Registry: registry(t, trigger())}
	res := e.Run(context.Background(), workflows.Definition{Trigger: step("trigger", "fake.trig")}, node.Values{"k": "v"})
	if res.Status != StatusSucceeded || res.Branch != BranchNone || !equalIDs(ids(res), []string{"trigger"}) {
		t.Fatalf("got %+v", res)
	}
}

func TestReactionsOnlyNoCondition(t *testing.T) {
	a, b := reaction("a"), reaction("b")
	e := &Engine{Registry: registry(t, trigger(), a, b)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a"), step("n2", "fake.b")},
	}, node.Values{})
	if res.Status != StatusSucceeded || res.Branch != BranchNone || a.calls != 1 || b.calls != 1 {
		t.Fatalf("got %+v", res)
	}
}

func TestUnknownTypeFails(t *testing.T) {
	a := reaction("a")
	e := &Engine{Registry: registry(t, trigger(), a)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.nope"), step("n2", "fake.a")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, node.ErrUnknownType) || a.calls != 0 {
		t.Fatalf("got %+v", res)
	}
}

func TestCancelledBeforeFirstStep(t *testing.T) {
	a := reaction("a")
	e := &Engine{Registry: registry(t, trigger(), a)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := e.Run(ctx, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, context.Canceled) || a.calls != 0 {
		t.Fatalf("got %+v", res)
	}
}

// cancelling is a node that cancels the run while it executes.
type cancelling struct {
	def    node.Definition
	cancel context.CancelFunc
}

func (c cancelling) Definition() node.Definition { return c.def }

func (c cancelling) Validate(node.Values) []node.FieldError { return nil }
func (c cancelling) Execute(context.Context, node.Input) (node.Values, error) {
	c.cancel()
	return node.Values{}, nil
}

func TestCancelledBetweenTwoSteps(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	first := cancelling{def: def("fake.first", node.KindReaction), cancel: cancel}
	second := reaction("second")
	e := &Engine{Registry: registry(t, trigger(), first, second)}
	res := e.Run(ctx, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.first"), step("n2", "fake.second")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, context.Canceled) || second.calls != 0 {
		t.Fatalf("got %+v", res)
	}
	if !equalIDs(ids(res), []string{"trigger", "n1"}) {
		t.Fatalf("steps %v", ids(res))
	}
}

func TestStepKeysAndParams(t *testing.T) {
	a := reaction("a")
	a.out = node.Values{"id": "42"}
	e := &Engine{Registry: registry(t, trigger(), a)}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{{ID: "n1", Type: "fake.a", Params: map[string]any{"to": "bob"}}},
	}, node.Values{"subject": "hi"})
	if res.Steps[0].ID != "trigger" || res.Steps[0].Type != "fake.trig" || res.Steps[0].Keys["subject"] != "hi" {
		t.Fatalf("trigger step %+v", res.Steps[0])
	}
	if res.Steps[1].ID != "n1" || res.Steps[1].Keys["id"] != "42" || res.Steps[1].Err != nil {
		t.Fatalf("n1 step %+v", res.Steps[1])
	}
	if a.params["to"] != "bob" {
		t.Fatalf("params received %v", a.params)
	}
}

func TestTokenByAuthMode(t *testing.T) {
	plain := reaction("plain")
	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	var asked string
	e := &Engine{
		Registry: registry(t, trigger(), plain, secure),
		Tokens: func(_ context.Context, service string) (string, error) {
			asked = service
			return "tok", nil
		},
	}
	res := e.Run(context.Background(), workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.plain"), step("n2", "secure.send")},
	}, node.Values{})
	if res.Status != StatusSucceeded {
		t.Fatalf("got %+v", res)
	}
	if plain.hadToken || !secure.hadToken {
		t.Fatalf("token: none-auth %v, oauth2 %v", plain.hadToken, secure.hadToken)
	}
	tok, err := secure.token(context.Background())
	if err != nil || tok != "tok" || asked != "secure" {
		t.Fatalf("token %q err %v service %q", tok, err, asked)
	}
}

func TestTokenWithoutSourceErrors(t *testing.T) {
	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	e := &Engine{Registry: registry(t, trigger(), secure)}
	e.Run(context.Background(), workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "secure.send")},
	}, node.Values{})
	if !secure.hadToken {
		t.Fatal("oauth2 node got no Token func")
	}
	if _, err := secure.token(context.Background()); err == nil {
		t.Fatal("Token() succeeded without a token source")
	}
}
