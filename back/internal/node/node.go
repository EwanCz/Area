// Package node defines what every workflow node offers the engine, and the
// registry that lists the node types of the product. The engine and the
// save-time validation use only this package, never a node type directly.
package node

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Kind says where a node may sit in a workflow.
type Kind string

const (
	// KindAction is a trigger: the event that starts a workflow.
	KindAction Kind = "action"
	// KindReaction is a task the product runs in response.
	KindReaction Kind = "reaction"
	// KindCondition chooses one of the two branches of a workflow.
	KindCondition Kind = "condition"
)

// ResultKey is the key a condition publishes: true sends the run down the
// "then" branch, false down the "else" branch.
const ResultKey = "result"

// ParamType is the type of value a parameter accepts.
type ParamType string

const (
	TypeString  ParamType = "string"
	TypeNumber  ParamType = "number"
	TypeBoolean ParamType = "boolean"
	// TypeAny accepts a string, a number or a boolean: the operands of a
	// condition, whose type depends on what the user compares.
	TypeAny ParamType = "any"
)

// Valid reports whether t is one of the declared parameter types.
func (t ParamType) Valid() bool {
	switch t {
	case TypeString, TypeNumber, TypeBoolean, TypeAny:
		return true
	}
	return false
}

// TypeOf returns the type of a value in the encoding/json types Values holds,
// and false for any other Go type or nil. It never returns TypeAny, which
// describes a parameter, not a value.
func TypeOf(v any) (ParamType, bool) {
	switch v.(type) {
	case string:
		return TypeString, true
	case float64:
		return TypeNumber, true
	case bool:
		return TypeBoolean, true
	}
	return "", false
}

// Param declares one parameter the user fills in the builder.
type Param struct {
	Name        string
	Type        ParamType
	Required    bool
	Secret      bool // masked in the builder and in the administration views
	Description string
	// Options lists the only values a string parameter accepts, offered as a
	// choice in the builder; nil for free text. A reference is not one of them.
	Options []string
	// Picker names what the builder offers to fill a string parameter besides
	// typing it, a value of the `picker` of back/openapi.yaml; empty for
	// nothing. It is a help to the user only: Validate and CheckParams accept
	// the same values with or without it.
	Picker string
}

// Detection says how a trigger learns that its event happened.
type Detection string

const (
	DetectionWebhook Detection = "webhook"
	DetectionPolling Detection = "polling"
)

// Definition describes a node type: who it is, what the user fills in and what
// it publishes for the nodes after it.
type Definition struct {
	Type        string // "<service>.<name>", e.g. "github.pull_request_opened"
	Kind        Kind
	Name        string
	Description string
	Params      []Param
	Keys        []string  // published keys, read by later nodes as {{ <node>.<key> }}
	Detection   Detection // triggers only, empty for the other kinds
}

// Service returns the service the node belongs to: the part of its type id
// before the dot.
func (d Definition) Service() string {
	service, _, _ := strings.Cut(d.Type, ".")
	return service
}

// Values maps a parameter or a key to its value, in the types encoding/json
// decodes: string, float64, bool.
type Values map[string]any

// Input is everything Execute may use. A node reads nothing else: no database,
// no queue, no other node.
type Input struct {
	Params Values // parameters for this step, with {{ <step id>.<key> }} references resolved
	HTTP   *http.Client
	// Token returns a valid access token of the user for the node's service;
	// nil when the service needs no credentials.
	Token func(ctx context.Context) (string, error)
	// Webhook returns the webhook the provider created with the consent of the
	// user, as the JSON object the provider sent; nil when the service needs no
	// OAuth2. Its token is a credential: it never goes in an error, a log or a
	// published key. Unlike Token, it never refreshes anything, so the
	// webhook of a connection works whatever its access token: only a node
	// that posts to a webhook calls it.
	Webhook func(ctx context.Context) (string, error)
	Logger  *slog.Logger
}

// FieldError names the parameter a value was refused for, and why.
type FieldError struct {
	Param   string
	Message string
}

func (e FieldError) Error() string { return e.Param + ": " + e.Message }

// Node is implemented by every node type.
type Node interface {
	// Definition describes the node type. It returns the same value every time.
	Definition() Definition
	// Validate checks params when a workflow is saved. It has no side effect
	// and makes no network call. It returns nil when params are valid.
	Validate(params Values) []FieldError
	// Execute does the node's work and returns the values of its published keys.
	Execute(ctx context.Context, in Input) (Values, error)
}

// Matcher is implemented by a trigger whose parameters narrow the events that
// start it: Matches reports whether the event data starts a workflow whose
// trigger has params. A trigger without it is started by every event of its
// type. It filters events; the Watch of a Watcher is what checks that the user
// may see them.
type Matcher interface {
	Matches(params, data Values) bool
}

// Watch is what one enabled workflow watches, in the terms of
// webhook.Delivery: an event starts the workflow only when it carries the same
// Resource. Subscription is where the service reports it from, recorded to
// tell what was checked.
type Watch struct {
	Subscription string
	Resource     string
}

// ErrNotWatchable is wrapped by the error of Watch when the user may not watch
// what the parameters name. It never says why (not installed, not visible), so
// a private resource's existence is not revealed. The error also wraps a
// FieldError naming the parameter.
var ErrNotWatchable = errors.New("the user cannot watch this")

// ErrTokenRefused is wrapped by an error of a node's service when it refuses
// the access token of the user, which had not expired: the user revoked it. The
// error never holds the token. Connecting the service again is what helps.
var ErrTokenRefused = errors.New("the service refused the token of the user")

// Watcher is implemented by a trigger whose events come from a place its user
// must be allowed to see. Watch is called when a workflow is enabled, never
// when it is saved: unlike Validate, it calls the service, with in.Token. Its
// errors never hold a token.
type Watcher interface {
	Watch(ctx context.Context, in Input) (Watch, error)
}

// Rechecker is a Watcher whose user's access can be checked
// again on each event, by what was recorded rather than by the parameters, so
// a place renamed since the workflow was enabled is still found. Recheck is
// given the Subscription the event came from and the Resource it concerns, and
// returns nil when the user of in may still see it, an error wrapping
// ErrNotWatchable when the service says they may not any more (the workflow is
// not started by this event), and any other error when the service could not
// tell (the caller tries again later). Its errors never hold a token.
//
// A Watcher without it is started on what was recorded when its workflow was
// enabled: losing access afterwards is not noticed.
type Rechecker interface {
	Watcher
	Recheck(ctx context.Context, in Input, w Watch) error
}

// ErrWatchChanged is wrapped by the error of Poll when what the user's token
// reaches is no longer what the workflow recorded when it was enabled (for a
// mailbox, another account): the poll must stop rather than start the
// workflow on what the user never chose to watch. It never holds a token.
var ErrWatchChanged = errors.New("the user's account is not the one recorded")

// Occurrence is one thing a poll found: the id the service gives it, which
// identifies the event (an event is stored once per id, so a poll that reads
// the same thing twice starts nothing twice), and the values of the trigger's
// keys.
type Occurrence struct {
	ID   string
	Data Values
}

// PollResult is what one poll found.
type PollResult struct {
	Occurrences []Occurrence
	// Complete is false when the poll stopped at its bound with more to read.
	// The caller must then keep its cursor where it was: the service gives no
	// order a caller could resume from, so what was not read cannot be told
	// from what was.
	Complete bool
}

// Poller is implemented by a trigger whose service sends no webhook: its
// events are found by asking the service. It is a Watcher, since what is
// polled is what an enabled workflow recorded as watched.
//
// Poll returns what happened after since, for the workflow trigger whose
// parameters are in.Params and whose Watch is w (the one recorded when it was
// enabled). It returns an error wrapping ErrWatchChanged when the token no
// longer reaches what w says. Reading the same thing in two polls is harmless
// (an overlap of two windows is expected): the caller stores each occurrence
// once by its id. Its errors never hold a token.
type Poller interface {
	Watcher
	Poll(ctx context.Context, in Input, w Watch, since time.Time) (PollResult, error)
}
