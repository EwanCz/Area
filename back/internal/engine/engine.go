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
	"time"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// defaultHTTPTimeout bounds every third-party call of a node when the caller
// gives no client.
const defaultHTTPTimeout = 30 * time.Second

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
)

// TokenSource returns a valid access token of the user userID for the OAuth2
// service named service.
type TokenSource func(ctx context.Context, userID uuid.UUID, service string) (string, error)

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
	// HTTP is handed to every node; nil means a client with a timeout.
	HTTP *http.Client
	// Tokens serves the credentials of OAuth2 services; nil makes the Token
	// of such a node fail with ErrNoCredentialSource.
	Tokens TokenSource
	// Ready returns an error when the user lacks a working connection to one
	// of the OAuth2 services a workflow needs: the run then fails before its
	// first node. nil checks nothing.
	Ready func(ctx context.Context, userID uuid.UUID, services []string) error
	// Logger is handed to every node; nil discards the logs.
	Logger *slog.Logger
}

// run holds the state of one Run call.
type run struct {
	e         *Engine
	userID    uuid.UUID // whose workflow runs
	http      *http.Client
	logger    *slog.Logger
	published map[string]node.Values // step id -> keys it published
	res       Result
}

// Run walks def, a workflow of the user userID, after its trigger published
// the keys trigger. When Ready refuses, no node runs. Steps run one
// at a time in the order of the definition: the reactions, the condition, then
// only the branch the condition chose; that branch ends the run. The first
// node error, unknown node type or cancelled context ends the run as failed
// and no later step runs. The context is checked before each step.
func (e *Engine) Run(ctx context.Context, userID uuid.UUID, def workflows.Definition, trigger node.Values) Result {
	r := &run{
		e:         e,
		userID:    userID,
		http:      e.HTTP,
		logger:    e.Logger,
		published: map[string]node.Values{def.Trigger.ID: trigger},
	}
	if r.http == nil {
		r.http = &http.Client{Timeout: defaultHTTPTimeout}
	}
	if r.logger == nil {
		r.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	r.res.Steps = append(r.res.Steps, StepResult{ID: def.Trigger.ID, Type: def.Trigger.Type, Keys: trigger})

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
	keys, ok := r.step(ctx, c.Step)
	if !ok {
		return nil, false
	}
	result, isBool := keys[node.ResultKey].(bool)
	if !isBool {
		// The condition's own step failed, not a later one: it says so, and
		// publishes nothing, as a failing node does.
		last := &r.res.Steps[len(r.res.Steps)-1]
		last.Err, last.Keys = ErrConditionResult, nil
		r.res.Err = fmt.Errorf("step %q: %w", c.ID, ErrConditionResult)
		return nil, false
	}
	if result {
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

// steps runs list in order and stops at the first failure, which it records.
func (r *run) steps(ctx context.Context, list []workflows.Step) bool {
	for _, s := range list {
		if _, ok := r.step(ctx, s); !ok {
			return false
		}
	}
	return true
}

// step runs one node and appends its StepResult. On failure it sets
// r.res.Err and returns false; the values a failing node returned are
// dropped, never published.
func (r *run) step(ctx context.Context, s workflows.Step) (node.Values, bool) {
	if err := ctx.Err(); err != nil {
		r.res.Err = fmt.Errorf("before step %q: %w", s.ID, err)
		return nil, false
	}
	params := r.resolve(s.Params)
	keys, err := r.execute(ctx, s.Type, params)
	if err == nil {
		if _, jsonErr := json.Marshal(keys); jsonErr != nil {
			err = fmt.Errorf("%w: %v", ErrKeysNotJSON, jsonErr)
		}
	}
	if err != nil {
		keys = nil // a failing node publishes nothing, whatever it returned
	}
	r.res.Steps = append(r.res.Steps, StepResult{ID: s.ID, Type: s.Type, Params: params, Keys: keys, Err: err})
	if err != nil {
		r.res.Err = fmt.Errorf("step %q: %w", s.ID, err)
		return nil, false
	}
	r.published[s.ID] = keys
	return keys, true
}

func (r *run) execute(ctx context.Context, nodeType string, params node.Values) (node.Values, error) {
	n, err := r.e.Registry.Node(nodeType)
	if err != nil {
		return nil, err
	}
	in := node.Input{Params: params, HTTP: r.http, Logger: r.logger}
	service := n.Definition().Service()
	svc, ok := r.e.Registry.Service(service)
	if !ok {
		return nil, fmt.Errorf("service %q is not registered", service)
	}
	if svc.Auth == node.AuthOAuth2 {
		in.Token = r.tokenFor(service)
	}
	return n.Execute(ctx, in)
}

// tokenFor binds the service name, which the node does not know it needs.
func (r *run) tokenFor(service string) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		if r.e.Tokens == nil {
			return "", fmt.Errorf("service %q: %w", service, ErrNoCredentialSource)
		}
		return r.e.Tokens(ctx, r.userID, service)
	}
}

// resolve returns the parameters a node receives. It hands them over as
// stored; replacing the {{ <step>.<key> }} references from r.published goes
// here.
func (r *run) resolve(params map[string]any) node.Values {
	return node.Values(params)
}
