package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// spy counts its calls and records what its last call received.
type spy struct {
	def     node.Definition
	out     node.Values
	err     error // returned together with out
	calls   int
	params  node.Values
	token   func(ctx context.Context) (string, error)
	webhook func(ctx context.Context) (string, error)
	onCall  func() // runs inside Execute, e.g. to cancel the run
	// useWebhook makes Execute ask for the webhook before it returns, as a
	// node that posts does.
	useWebhook bool
}

func (s *spy) Definition() node.Definition            { return s.def }
func (s *spy) Validate(node.Values) []node.FieldError { return nil }
func (s *spy) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	s.calls++
	s.params = in.Params
	s.token = in.Token
	s.webhook = in.Webhook
	if s.onCall != nil {
		s.onCall()
	}
	if s.useWebhook {
		_, _ = in.Webhook(ctx)
	}
	return s.out, s.err
}

var errBoom = errors.New("boom")

// bob is the user whose workflows run.
var bob = uuid.MustParse("6f1d2b9e-3c4a-4e5f-8a7b-9c0d1e2f3a4b")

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

func TestThenBranchTaken(t *testing.T) {
	c, a, b := condition(true), reaction("a"), reaction("b")
	r := registry(t, trigger(), c, a, b)
	e := &Engine{Registry: r}
	res := e.Run(context.Background(), bob, workflows.Definition{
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
	if !slices.Equal(ids(res), []string{"trigger", "cond", "n1"}) {
		t.Fatalf("steps %v", ids(res))
	}
}

func TestElseBranchTaken(t *testing.T) {
	c, a, b := condition(false), reaction("a"), reaction("b")
	e := &Engine{Registry: registry(t, trigger(), c, a, b)}
	res := e.Run(context.Background(), bob, workflows.Definition{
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
	res := e.Run(context.Background(), bob, workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n1", "fake.a")},
			Else: []workflows.Step{step("n2", "fake.b"), step("n3", "fake.d")}},
	}, node.Values{})
	if !slices.Equal(ids(res), []string{"trigger", "cond", "n2", "n3"}) || a.calls != 0 {
		t.Fatalf("steps %v, then calls %d", ids(res), a.calls)
	}
}

func TestConditionWithEmptyChosenBranch(t *testing.T) {
	c, a := condition(false), reaction("a")
	e := &Engine{Registry: registry(t, trigger(), c, a)}
	res := e.Run(context.Background(), bob, workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
			Then: []workflows.Step{step("n1", "fake.a")}},
	}, node.Values{})
	if res.Status != StatusSucceeded || res.Branch != BranchElse {
		t.Fatalf("got %+v", res)
	}
	if !slices.Equal(ids(res), []string{"trigger", "cond"}) || a.calls != 0 {
		t.Fatalf("steps %v", ids(res))
	}
}

func TestSecondNodeFailsThirdNeverRuns(t *testing.T) {
	a, b, c := reaction("a"), reaction("b"), reaction("c")
	b.err = errBoom
	e := &Engine{Registry: registry(t, trigger(), a, b, c)}
	res := e.Run(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a"), step("n2", "fake.b"), step("n3", "fake.c")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, errBoom) {
		t.Fatalf("got %+v", res)
	}
	if c.calls != 0 || !slices.Equal(ids(res), []string{"trigger", "n1", "n2"}) {
		t.Fatalf("steps %v, third calls %d", ids(res), c.calls)
	}
	last := res.Steps[len(res.Steps)-1]
	if !errors.Is(last.Err, errBoom) {
		t.Fatalf("failing step Err = %v", last.Err)
	}
	// The parameters stay with the failing step: they say what it was asked.
	if last.Params["to"] != "a" {
		t.Fatalf("failing step Params = %v, want the parameters it received", last.Params)
	}
}

func TestANodeThatPublishesAValueJSONCannotHoldFails(t *testing.T) {
	a, b := reaction("a"), reaction("b")
	a.out = node.Values{"ratio": math.NaN()}
	e := &Engine{Registry: registry(t, trigger(), a, b)}
	res := e.Run(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a"), step("n2", "fake.b")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, ErrKeysNotJSON) {
		t.Fatalf("got %+v, want failed with ErrKeysNotJSON", res)
	}
	if last := res.Steps[len(res.Steps)-1]; last.ID != "n1" || last.Keys != nil || !errors.Is(last.Err, ErrKeysNotJSON) {
		t.Fatalf("last step %+v, want n1 failed without keys", last)
	}
	if b.calls != 0 {
		t.Fatalf("n2 ran %d times, want 0", b.calls)
	}
}

func TestFailedNodePartialValuesAreNotPublished(t *testing.T) {
	a := reaction("a")
	a.out = node.Values{"id": "partial"}
	a.err = errBoom
	e := &Engine{Registry: registry(t, trigger(), a)}
	res := e.Run(context.Background(), bob, workflows.Definition{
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
	res := e.Run(context.Background(), bob, workflows.Definition{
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
			res := e.Run(context.Background(), bob, workflows.Definition{
				Trigger: step("trigger", "fake.trig"),
				Condition: &workflows.Condition{Step: step("cond", "fake.cond"),
					Then: []workflows.Step{step("n1", "fake.a")}, Else: []workflows.Step{step("n2", "fake.a")}},
			}, node.Values{})
			if res.Status != StatusFailed || res.Err == nil || res.Branch != BranchNone || a.calls != 0 {
				t.Fatalf("got %+v, calls %d", res, a.calls)
			}
			// The run shows which step failed: the condition, without keys.
			last := res.Steps[len(res.Steps)-1]
			if last.ID != "cond" || !errors.Is(last.Err, ErrConditionResult) || last.Keys != nil {
				t.Fatalf("last step %+v, want cond failed with ErrConditionResult and no keys", last)
			}
		})
	}
}

func TestNoReactionNoCondition(t *testing.T) {
	e := &Engine{Registry: registry(t, trigger())}
	res := e.Run(context.Background(), bob, workflows.Definition{Trigger: step("trigger", "fake.trig")}, node.Values{"k": "v"})
	if res.Status != StatusSucceeded || res.Branch != BranchNone || !slices.Equal(ids(res), []string{"trigger"}) {
		t.Fatalf("got %+v", res)
	}
}

func TestReactionsOnlyNoCondition(t *testing.T) {
	a, b := reaction("a"), reaction("b")
	e := &Engine{Registry: registry(t, trigger(), a, b)}
	res := e.Run(context.Background(), bob, workflows.Definition{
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
	res := e.Run(context.Background(), bob, workflows.Definition{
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
	res := e.Run(ctx, bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.a")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, context.Canceled) || a.calls != 0 {
		t.Fatalf("got %+v", res)
	}
}

func TestCancelledBetweenTwoSteps(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	first := reaction("first")
	first.onCall = cancel
	second := reaction("second")
	e := &Engine{Registry: registry(t, trigger(), first, second)}
	res := e.Run(ctx, bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.first"), step("n2", "fake.second")},
	}, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, context.Canceled) || second.calls != 0 {
		t.Fatalf("got %+v", res)
	}
	if !slices.Equal(ids(res), []string{"trigger", "n1"}) {
		t.Fatalf("steps %v", ids(res))
	}
}

func TestStepKeysAndParams(t *testing.T) {
	a := reaction("a")
	a.out = node.Values{"id": "42"}
	e := &Engine{Registry: registry(t, trigger(), a)}
	res := e.Run(context.Background(), bob, workflows.Definition{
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
	if res.Steps[0].Params != nil || res.Steps[1].Params["to"] != "bob" {
		t.Fatalf("step params = %v, %v, want none for the trigger and what n1 received", res.Steps[0].Params, res.Steps[1].Params)
	}
}

func TestTokenByAuthMode(t *testing.T) {
	plain := reaction("plain")
	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	var asked string
	var askedFor uuid.UUID
	e := &Engine{
		Registry: registry(t, trigger(), plain, secure),
		Tokens: func(_ context.Context, user uuid.UUID, service string) (string, error) {
			asked, askedFor = service, user
			return "tok", nil
		},
	}
	res := e.Run(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.plain"), step("n2", "secure.send")},
	}, node.Values{})
	if res.Status != StatusSucceeded {
		t.Fatalf("got %+v", res)
	}
	if plain.token != nil || secure.token == nil {
		t.Fatalf("token: none-auth %v, oauth2 %v", plain.token != nil, secure.token != nil)
	}
	tok, err := secure.token(context.Background())
	if err != nil || tok != "tok" || asked != "secure" || askedFor != bob {
		t.Fatalf("token %q err %v service %q of the user %s", tok, err, asked, askedFor)
	}
}

func TestTokenWithoutSourceErrors(t *testing.T) {
	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	e := &Engine{Registry: registry(t, trigger(), secure)}
	e.Run(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "secure.send")},
	}, node.Values{})
	if secure.token == nil {
		t.Fatal("oauth2 node got no Token func")
	}
	if _, err := secure.token(context.Background()); err == nil {
		t.Fatal("Token() succeeded without a token source")
	}
}

func TestWebhookByAuthMode(t *testing.T) {
	plain := reaction("plain")
	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	var asked string
	var askedFor uuid.UUID
	e := &Engine{
		Registry: registry(t, trigger(), plain, secure),
		Webhooks: func(_ context.Context, user uuid.UUID, service string) (string, error) {
			asked, askedFor = service, user
			return `{"id":"1"}`, nil
		},
	}
	res := e.Run(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.plain"), step("n2", "secure.send")},
	}, node.Values{})
	if res.Status != StatusSucceeded {
		t.Fatalf("got %+v", res)
	}
	if plain.webhook != nil || secure.webhook == nil {
		t.Fatalf("webhook: none-auth %v, oauth2 %v", plain.webhook != nil, secure.webhook != nil)
	}
	if asked != "" {
		t.Fatalf("the source was asked for %q before the node asked", asked)
	}
	got, err := secure.webhook(context.Background())
	if err != nil || got != `{"id":"1"}` || asked != "secure" || askedFor != bob {
		t.Fatalf("webhook %q err %v service %q of the user %s", got, err, asked, askedFor)
	}
}

func TestWebhookWithoutSourceErrors(t *testing.T) {
	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	e := &Engine{Registry: registry(t, trigger(), secure)}
	e.Run(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "secure.send")},
	}, node.Values{})
	if secure.webhook == nil {
		t.Fatal("oauth2 node got no Webhook func")
	}
	if _, err := secure.webhook(context.Background()); !errors.Is(err, ErrNoCredentialSource) {
		t.Fatalf("Webhook() error = %v, want ErrNoCredentialSource", err)
	}
}

// breaks is what a fake Engine.Break received.
type breaks struct {
	calls                    int
	user                     uuid.UUID
	service, reason, webhook string
	err                      error
}

func (b *breaks) record(_ context.Context, user uuid.UUID, service, reason, webhook string) error {
	b.calls++
	b.user, b.service, b.reason, b.webhook = user, service, reason, webhook
	return b.err
}

func runSecure(t *testing.T, e *Engine) Result {
	t.Helper()
	return e.Run(context.Background(), bob, workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "secure.send")},
	}, node.Values{})
}

func TestAStepFailingWithAConnectionCodeBreaksTheConnectionItUsed(t *testing.T) {
	secure := &spy{def: def("secure.send", node.KindReaction), useWebhook: true,
		err: node.Fail("connection.webhook_deleted", errors.New("discord answered 404"))}
	var b breaks
	e := &Engine{
		Registry: registry(t, trigger(), secure),
		Webhooks: func(context.Context, uuid.UUID, string) (string, error) { return `{"id":"1"}`, nil },
		Break:    b.record,
	}
	res := runSecure(t, e)
	if res.Status != StatusFailed || node.CodeOf(res.Err) != "connection.webhook_deleted" || node.CodeOf(res.Steps[1].Err) != "connection.webhook_deleted" {
		t.Fatalf("the run is %+v, want it failed with the code of the step kept", res)
	}
	if b.calls != 1 || b.user != bob || b.service != "secure" || b.reason != "connection.webhook_deleted" || b.webhook != `{"id":"1"}` {
		t.Errorf("Break received %+v, want one call for bob, secure, the code and the webhook used", b)
	}
}

func TestAStepFailureThatIsNotAConnectionOneBreaksNothing(t *testing.T) {
	for name, err := range map[string]error{
		"a plain error":          errBoom,
		"another code":           node.Fail("discord.rate_limited", errBoom),
		"a code that only looks": node.Fail("xconnection.webhook_deleted", errBoom),
	} {
		t.Run(name, func(t *testing.T) {
			secure := &spy{def: def("secure.send", node.KindReaction), useWebhook: true, err: err}
			var b breaks
			e := &Engine{
				Registry: registry(t, trigger(), secure),
				Webhooks: func(context.Context, uuid.UUID, string) (string, error) { return `{"id":"1"}`, nil },
				Break:    b.record,
			}
			if res := runSecure(t, e); res.Status != StatusFailed || b.calls != 0 {
				t.Errorf("status %s, Break called %d times, want a failed run and no call", res.Status, b.calls)
			}
		})
	}
}

// A connection is broken for the webhook that failed: a step that never asked
// for one has none to name, so no connection is touched.
func TestAConnectionCodeWithoutAWebhookBreaksNothing(t *testing.T) {
	secure := &spy{def: def("secure.send", node.KindReaction), err: node.Fail("connection.webhook_refused", errBoom)}
	var b breaks
	e := &Engine{Registry: registry(t, trigger(), secure), Break: b.record}
	if res := runSecure(t, e); res.Status != StatusFailed || b.calls != 0 {
		t.Errorf("status %s, Break called %d times, want a failed run and no call", res.Status, b.calls)
	}
}

// A Break that fails changes nothing in the step: it failed for the reason it
// gave, and the failure is recorded as such.
func TestABreakThatFailsKeepsTheErrorOfTheStep(t *testing.T) {
	secure := &spy{def: def("secure.send", node.KindReaction), useWebhook: true, err: node.Fail("connection.webhook_refused", errBoom)}
	b := breaks{err: errors.New("database down")}
	e := &Engine{
		Registry: registry(t, trigger(), secure),
		Webhooks: func(context.Context, uuid.UUID, string) (string, error) { return `{"id":"1"}`, nil },
		Break:    b.record,
	}
	res := runSecure(t, e)
	if b.calls != 1 || res.Status != StatusFailed || !errors.Is(res.Err, errBoom) || node.CodeOf(res.Err) != "connection.webhook_refused" {
		t.Errorf("Break called %d times, run %+v, want the step's own error", b.calls, res)
	}
}

// The first reaction needs no connection: it must not run either.
func TestABlockedWorkflowRunsNoNodeUntilItsServiceIsConnected(t *testing.T) {
	plain, secure := reaction("plain"), &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	c := condition(true)
	blocked := fmt.Errorf("%w: secure: connection.missing", connections.ErrBlocked)
	answer := blocked
	var askedFor uuid.UUID
	var asked []string
	e := &Engine{
		Registry: registry(t, trigger(), plain, secure, c),
		Ready: func(_ context.Context, user uuid.UUID, services []string) error {
			askedFor, asked = user, services
			return answer
		},
	}
	d := workflows.Definition{
		Trigger:   step("trigger", "fake.trig"),
		Reactions: []workflows.Step{step("n1", "fake.plain"), step("n2", "secure.send")},
		Condition: &workflows.Condition{Step: step("cond", "fake.cond"), Else: []workflows.Step{step("n3", "secure.send")}},
	}

	res := e.Run(t.Context(), bob, d, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, connections.ErrBlocked) || !strings.Contains(res.Err.Error(), "secure: connection.missing") {
		t.Errorf("run %s, err %v; want failed, with the service that blocks", res.Status, res.Err)
	}
	if plain.calls+secure.calls+c.calls != 0 || !slices.Equal(ids(res), []string{"trigger"}) {
		t.Errorf("a blocked run called %d nodes, steps %v; want none, only the trigger", plain.calls+secure.calls+c.calls, ids(res))
	}
	if askedFor != bob || !slices.Equal(asked, []string{"secure"}) {
		t.Errorf("asked for the services %v of %s, want secure of bob", asked, askedFor)
	}

	answer = nil // the user connected the service
	res = e.Run(t.Context(), bob, d, node.Values{})
	if res.Status != StatusSucceeded || plain.calls != 1 || secure.calls != 1 {
		t.Errorf("once connected: run %s, err %v, calls %d and %d; want succeeded, 1 and 1", res.Status, res.Err, plain.calls, secure.calls)
	}
}

// The real store behind Ready, from the disconnection to the reconnection.
func TestAWorkflowOfADisconnectedServiceFailsWithItsReason(t *testing.T) {
	db := dbtest.MigratedDB(t)
	user := dbtest.User(t, db, "bob")
	store := dbtest.Connections(t, db)
	connect := func() {
		t.Helper()
		if _, err := store.Save(t.Context(), connections.Connection{UserID: user, Service: "secure", AccessToken: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	e := &Engine{Registry: registry(t, trigger(), secure), Ready: store.Ready}
	d := workflows.Definition{Trigger: step("trigger", "fake.trig"), Reactions: []workflows.Step{step("n1", "secure.send")}}

	connect()
	if res := e.Run(t.Context(), user, d, node.Values{}); res.Status != StatusSucceeded || secure.calls != 1 {
		t.Fatalf("connected: run %s, err %v, %d calls", res.Status, res.Err, secure.calls)
	}
	if _, err := store.Delete(t.Context(), user, "secure"); err != nil {
		t.Fatal(err)
	}
	res := e.Run(t.Context(), user, d, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, connections.ErrBlocked) || secure.calls != 1 {
		t.Errorf("disconnected: run %s, err %v, %d calls; want failed as blocked, no new call", res.Status, res.Err, secure.calls)
	}
	connect()
	if res := e.Run(t.Context(), user, d, node.Values{}); res.Status != StatusSucceeded || secure.calls != 2 {
		t.Errorf("connected again: run %s, err %v, %d calls; want succeeded, 2", res.Status, res.Err, secure.calls)
	}
}

// A reaction asks for its token with the store and the refresh behind it.
func TestAReactionGetsARefreshedTokenUntilTheUserRevokesIt(t *testing.T) {
	db := dbtest.MigratedDB(t)
	user := dbtest.User(t, db, "bob")
	store := dbtest.Connections(t, db)
	refresh, expired := "refresh-old", time.Now().Add(-time.Hour)
	if _, err := store.Save(t.Context(), connections.Connection{UserID: user, Service: "secure", AccessToken: "access-old", RefreshToken: &refresh, ExpiresAt: &expired}); err != nil {
		t.Fatal(err)
	}
	revoked := false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if revoked {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"access_token":"access-new","refresh_token":"refresh-new","expires_in":3600}`)
	}))
	defer provider.Close()
	tokens := connections.NewTokens(store, map[string]*oauth2.Config{"secure": {Endpoint: oauth2.Endpoint{TokenURL: provider.URL, AuthStyle: oauth2.AuthStyleInParams}}}, httpclient.New(httpclient.Defaults))

	secure := &spy{def: def("secure.send", node.KindReaction), out: node.Values{}}
	var token string
	secure.onCall = func() { token, secure.err = secure.token(t.Context()) }
	e := &Engine{Registry: registry(t, trigger(), secure), Tokens: tokens.Token, Ready: store.Ready}
	d := workflows.Definition{Trigger: step("trigger", "fake.trig"), Reactions: []workflows.Step{step("n1", "secure.send")}}

	if res := e.Run(t.Context(), user, d, node.Values{}); res.Status != StatusSucceeded || token != "access-new" {
		t.Fatalf("run %s, err %v, token %q; want succeeded with access-new", res.Status, res.Err, token)
	}
	// Days later the new token expired too, and the user had revoked the access.
	revoked = true
	if err := db.Exec("UPDATE connections SET expires_at = ?", expired).Error; err != nil {
		t.Fatal(err)
	}
	res := e.Run(t.Context(), user, d, node.Values{})
	if res.Status != StatusFailed || !errors.Is(res.Err, connections.ErrBlocked) || !strings.Contains(res.Err.Error(), "connection.refresh_refused") {
		t.Errorf("revoked: run %s, err %v; want failed as blocked, with the reason", res.Status, res.Err)
	}
	calls := secure.calls
	if res := e.Run(t.Context(), user, d, node.Values{}); res.Status != StatusFailed || secure.calls != calls {
		t.Errorf("once broken: run %s, %d more calls; want failed before its first node", res.Status, secure.calls-calls)
	}
}
