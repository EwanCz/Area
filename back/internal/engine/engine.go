// Package engine walks a workflow once its trigger fired: it runs the
// reactions in order, then the condition, then the branch the condition chose.
// It uses the node registry and the shape of a workflow only; it does not
// load workflows, queue runs or store them.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// Status is how a run ended.
type Status string

const (
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

// Branch is the side of the condition a run took.
type Branch string

const (
	// BranchNone: the workflow has no condition, or the run ended before one
	// was chosen.
	BranchNone Branch = ""
	BranchThen Branch = "then"
	BranchElse Branch = "else"
)

var (
	// ErrNoCredentialSource is what a node's Token returns when the engine
	// was built without a TokenSource.
	ErrNoCredentialSource = errors.New("no credential source")
	// ErrConditionResult is the error of a condition that does not publish a
	// boolean under node.ResultKey.
	ErrConditionResult = errors.New("condition did not publish a boolean result")
	// ErrKeysNotJSON fails a step whose node published a value JSON cannot
	// hold (a NaN, a channel): node.Values holds JSON values only, and a run
	// is stored and shown as JSON.
	ErrKeysNotJSON = errors.New("node published a value JSON cannot hold")
	// ErrNotRecorded ends a run whose Replay.Record failed: the step ran but
	// is not recorded, so the run must not be recorded as ended either.
	ErrNotRecorded = errors.New("step not recorded")
	// ErrMissingValue fails a step when a {{ <step id>.<key> }} reference names
	// a step or key not published in this run, or published as nil.
	ErrMissingValue = errors.New("missing value")
	// ErrInvalidReference fails a step when a {{ … }} reaches run time without
	// the <step id>.<key> form save-time validation requires.
	ErrInvalidReference = errors.New("invalid reference")
)

// TokenSource returns a valid access token of the user userID for the OAuth2
// service named service.
type TokenSource func(ctx context.Context, userID uuid.UUID, service string) (string, error)

// WebhookSource returns the webhook of the user userID's connection to the
// OAuth2 service named service, as the JSON the provider sent. It does not
// refresh any token.
type WebhookSource func(ctx context.Context, userID uuid.UUID, service string) (string, error)

// BreakFunc marks the connection of the user userID to the OAuth2 service
// named service as broken because of reason, a code of the connection.*
// family. webhook is the webhook the failing step used: the implementation
// breaks the connection only while it still holds that webhook, so a user who
// connected again meanwhile keeps the new connection. It is idempotent.
type BreakFunc func(ctx context.Context, userID uuid.UUID, service, reason, webhook string) error

// StepResult is one step that was executed.
type StepResult struct {
	ID   string
	Type string
	// Params are the parameters the node received; nil for the trigger,
	// which no node executes.
	Params node.Values
	// Keys are the values the step published; nil when the step failed, even
	// if its node returned some with the error.
	Keys node.Values
	Err  error
}

// Result is the outcome of a run.
type Result struct {
	Status Status
	// Steps lists the steps that were executed, in execution order: the
	// trigger first (with the trigger's keys, nothing is executed for it),
	// then each node run, the failing one included. A step that never ran is
	// absent.
	Steps []StepResult
	// Branch is set as soon as the condition chose one, even when that
	// branch is empty.
	Branch Branch
	// Err is why the run failed; nil when it succeeded.
	Err error
}

// Engine runs workflows. Its fields are read-only once Run is called, so one
// Engine may serve several runs at the same time.
type Engine struct {
	Registry *node.Registry
	// HTTP is handed to every node: the shared client of the process
	// (httpclient.New). nil means httpclient.Default.
	HTTP *http.Client
	// Tokens serves the credentials of OAuth2 services; nil makes the Token
	// of such a node fail with ErrNoCredentialSource.
	Tokens TokenSource
	// Webhooks serves the webhooks of the connections to OAuth2 services; nil
	// makes the Webhook of such a node fail with ErrNoCredentialSource.
	Webhooks WebhookSource
	// Break marks a connection broken when a step failed with a Failure whose
	// code starts with "connection." (the provider says the user's webhook is
	// gone or refused): the user then sees the service as not working and
	// connects it again, instead of every run failing the same way. nil breaks
	// nothing. A failing Break is logged and never changes the step's error.
	Break BreakFunc
	// Ready returns an error when the user lacks a working connection to one
	// of the OAuth2 services a workflow needs: the run then fails before its
	// first node. nil checks nothing.
	Ready func(ctx context.Context, userID uuid.UUID, services []string) error
	// Logger is handed to every node; nil discards the logs.
	Logger *slog.Logger
}

// Replay is what an earlier attempt of the same run already did, and where
// each step is recorded as soon as it ends, so that a run cut halfway resumes
// without calling a finished step again (ADR 0003).
type Replay struct {
	// Done are the steps an earlier attempt recorded, in any order. A step
	// found here is not executed: a succeeded one publishes its recorded
	// keys again, so a condition keeps its branch; a failed one ends the run
	// with its error, as its node may have acted before failing.
	Done []StepResult
	// Record commits a step that just ended, at its position in the order
	// of the run (the trigger is 0), before the next step runs. A replay
	// gives each step the position of its first attempt. An error ends the
	// run with ErrNotRecorded. A step whose node failed once the context was
	// cancelled (not past its deadline) is not recorded: it did not fail, it
	// was interrupted. nil records nothing.
	Record func(ctx context.Context, position int, st StepResult) error
}

// run holds the state of one Run call.
type run struct {
	e         *Engine
	userID    uuid.UUID // whose workflow runs
	http      *http.Client
	logger    *slog.Logger
	published map[string]node.Values                                       // step id -> keys it published
	done      map[string]StepResult                                        // step id -> what an earlier attempt recorded
	record    func(ctx context.Context, position int, st StepResult) error // Replay.Record
	res       Result
}

// Run walks def, a workflow of the user userID, after its trigger published
// the keys trigger. When Ready refuses, no node runs. Steps run one
// at a time in the order of the definition: the reactions, the condition, then
// only the branch the condition chose; that branch ends the run. The first
// node error, unknown node type or cancelled context ends the run as failed
// and no later step runs. The context is checked before each step.
func (e *Engine) Run(ctx context.Context, userID uuid.UUID, def workflows.Definition, trigger node.Values) Result {
	return e.Resume(ctx, userID, def, trigger, Replay{})
}

// Resume is Run for an attempt of a run that may have begun before: the steps
// in rp.Done are taken as they were recorded instead of being executed, and
// each step executed is handed to rp.Record as soon as it ends. Ready is
// checked again, so a connection revoked in between fails the run.
func (e *Engine) Resume(ctx context.Context, userID uuid.UUID, def workflows.Definition, trigger node.Values, rp Replay) Result {
	r := &run{
		e:         e,
		userID:    userID,
		http:      e.HTTP,
		logger:    e.Logger,
		published: map[string]node.Values{def.Trigger.ID: trigger},
		done:      make(map[string]StepResult, len(rp.Done)),
		record:    rp.Record,
	}
	for _, st := range rp.Done {
		r.done[st.ID] = st
	}
	if r.http == nil {
		r.http = httpclient.Default()
	}
	if r.logger == nil {
		r.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	trig := StepResult{ID: def.Trigger.ID, Type: def.Trigger.Type, Keys: trigger}
	_, recorded := r.done[trig.ID]
	committed := recorded || r.commit(ctx, trig)
	r.res.Steps = append(r.res.Steps, trig)
	if !committed {
		return r.fail()
	}

	if e.Ready != nil {
		if err := e.Ready(ctx, userID, def.OAuth2Services(e.Registry)); err != nil {
			r.res.Err = err
			return r.fail()
		}
	}
	if !r.steps(ctx, def.Reactions) {
		return r.fail()
	}
	if c := def.Condition; c != nil {
		chosen, ok := r.branch(ctx, c)
		if !ok || !r.steps(ctx, chosen) {
			return r.fail()
		}
	}
	r.res.Status = StatusSucceeded
	return r.res
}

// branch runs the condition and returns the steps of the side it chose, which
// it records in the result even when that side is empty.
func (r *run) branch(ctx context.Context, c *workflows.Condition) ([]workflows.Step, bool) {
	keys, ok := r.step(ctx, c.Step, conditionResult)
	if !ok {
		return nil, false
	}
	if keys[node.ResultKey].(bool) { // conditionResult checked it is a bool
		r.res.Branch = BranchThen
		return c.Then, true
	}
	r.res.Branch = BranchElse
	return c.Else, true
}

func (r *run) fail() Result {
	r.res.Status = StatusFailed
	return r.res
}

// conditionResult fails a condition that does not publish a boolean under
// node.ResultKey: its own step fails, not a later one, and publishes nothing.
func conditionResult(keys node.Values) error {
	if _, isBool := keys[node.ResultKey].(bool); !isBool {
		return ErrConditionResult
	}
	return nil
}

// steps runs list in order and stops at the first failure, which it records.
func (r *run) steps(ctx context.Context, list []workflows.Step) bool {
	for _, s := range list {
		if _, ok := r.step(ctx, s, nil); !ok {
			return false
		}
	}
	return true
}

// step resolves s's references, runs its node, appends its StepResult and
// commits it. check, when not nil, fails a node whose keys do not fit its
// place. On failure it sets r.res.Err and returns false; when resolution
// fails the node is never called, and the values a failing node returned are
// dropped, never published. A step an earlier attempt recorded is taken as it
// was, without running its node.
func (r *run) step(ctx context.Context, s workflows.Step, check func(node.Values) error) (node.Values, bool) {
	if done, ok := r.done[s.ID]; ok {
		// Checked again, so a row written by other code than commit can
		// never make branch read a condition without a boolean.
		if done.Err == nil && check != nil {
			if err := check(done.Keys); err != nil {
				done.Keys, done.Err = nil, err
			}
		}
		return r.end(done)
	}
	if err := ctx.Err(); err != nil {
		r.res.Err = fmt.Errorf("before step %q: %w", s.ID, err)
		return nil, false
	}
	n, err := r.e.Registry.Node(s.Type)
	var params, keys node.Values
	if err == nil {
		params, err = r.resolve(s.Params, n.Definition())
	}
	if err == nil {
		keys, err = r.execute(ctx, n, params)
	}
	if err == nil {
		if _, jsonErr := json.Marshal(keys); jsonErr != nil {
			err = fmt.Errorf("%w: %v", ErrKeysNotJSON, jsonErr)
		}
	}
	if err == nil && check != nil {
		err = check(keys)
	}
	if err != nil {
		keys = nil // a failing node publishes nothing, whatever it returned
	}
	st := StepResult{ID: s.ID, Type: s.Type, Params: params, Keys: keys, Err: err}
	// A node that failed because the context was cancelled (the stop of the
	// worker) was cut, not failed: it stays unrecorded, so a later attempt
	// runs it again. A deadline is a failure like any other.
	if (err == nil || !errors.Is(ctx.Err(), context.Canceled)) && !r.commit(ctx, st) {
		r.res.Steps = append(r.res.Steps, st)
		return nil, false
	}
	return r.end(st)
}

// end appends st, a step that ended, to the result and publishes its keys.
// A failed st ends the run with its error.
func (r *run) end(st StepResult) (node.Values, bool) {
	r.res.Steps = append(r.res.Steps, st)
	if st.Err != nil {
		r.res.Err = fmt.Errorf("step %q: %w", st.ID, st.Err)
		return nil, false
	}
	r.published[st.ID] = st.Keys
	return st.Keys, true
}

// commit hands st to Record, at the position it takes next in the result. On
// an error it sets r.res.Err and returns false.
func (r *run) commit(ctx context.Context, st StepResult) bool {
	if r.record == nil {
		return true
	}
	if err := r.record(ctx, len(r.res.Steps), st); err != nil {
		r.res.Err = fmt.Errorf("step %q: %w: %w", st.ID, ErrNotRecorded, err)
		return false
	}
	return true
}

func (r *run) execute(ctx context.Context, n node.Node, params node.Values) (node.Values, error) {
	in, err := r.e.Registry.Input(n, params, r.http, r.logger, r.token)
	if err != nil {
		return nil, err
	}
	service, used := n.Definition().Service(), ""
	if in.Token != nil { // the service is an OAuth2 one
		in.Webhook = func(ctx context.Context) (string, error) {
			webhook, err := r.webhook(ctx, service)
			used = webhook
			return webhook, err
		}
	}
	keys, err := n.Execute(ctx, in)
	if code := node.CodeOf(err); strings.HasPrefix(code, connectionCodes) {
		r.breakConnection(ctx, service, code, used)
	}
	return keys, err
}

// connectionCodes starts the codes of the failures that break a connection.
const connectionCodes = "connection."

// breakConnection marks the connection of the run's user to service as broken
// because of reason, a failure of a step that used webhook. It only logs what
// goes wrong: the step already failed, and says why.
func (r *run) breakConnection(ctx context.Context, service, reason, webhook string) {
	if r.e.Break == nil || webhook == "" {
		return
	}
	if err := r.e.Break(ctx, r.userID, service, reason, webhook); err != nil {
		r.logger.WarnContext(ctx, "marking a connection broken", "service", service, "reason", reason, "err", err)
	}
}

// webhook returns the webhook of the user of the run for service.
func (r *run) webhook(ctx context.Context, service string) (string, error) {
	if r.e.Webhooks == nil {
		return "", fmt.Errorf("service %q: %w", service, ErrNoCredentialSource)
	}
	return r.e.Webhooks(ctx, r.userID, service)
}

// token returns a token of the user of the run for service.
func (r *run) token(ctx context.Context, service string) (string, error) {
	if r.e.Tokens == nil {
		return "", fmt.Errorf("service %q: %w", service, ErrNoCredentialSource)
	}
	return r.e.Tokens(ctx, r.userID, service)
}
