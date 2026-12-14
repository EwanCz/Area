// Package nodetest helps test node types: Conformance checks a node keeps the
// contract of package node, and Fake is a node type that exists only in tests.
// Only tests import it.
package nodetest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
)

// Conformance fails t unless n passes node.Check and its Validate refuses
// every required parameter left out, an undeclared parameter, and a value of
// the wrong type for each parameter: the rules of node.CheckParams, which a
// node that skips it would break.
func Conformance(t *testing.T, n node.Node) {
	t.Helper()
	d := n.Definition()
	if err := node.Check(d); err != nil {
		t.Fatal(err)
	}
	refused := make(map[string]bool)
	for _, e := range n.Validate(node.Values{}) {
		refused[e.Param] = true
	}
	for _, p := range d.Params {
		if p.Required && !refused[p.Name] {
			t.Errorf("%s: Validate accepts a workflow without the required parameter %q", d.Type, p.Name)
		}
	}
	const undeclared = "not_a_parameter"
	if !refuses(n, node.Values{undeclared: "x"}, undeclared) {
		t.Errorf("%s: Validate accepts the undeclared parameter %q", d.Type, undeclared)
	}
	for _, p := range d.Params {
		if v := misfit(p.Type); !refuses(n, node.Values{p.Name: v}, p.Name) {
			t.Errorf("%s: Validate accepts %#v for the %s parameter %q", d.Type, v, p.Type, p.Name)
		}
	}
}

// refuses reports whether n's Validate refuses param in params.
func refuses(n node.Node, params node.Values, param string) bool {
	for _, e := range n.Validate(params) {
		if e.Param == param {
			return true
		}
	}
	return false
}

// misfit returns a value no parameter of type t accepts.
func misfit(t node.ParamType) any {
	switch t {
	case node.TypeString:
		return 1.0
	case node.TypeNumber:
		return true
	case node.TypeBoolean:
		return 1.0
	}
	return []any{} // TypeAny accepts every value but a list or an object
}

// Fake is a node type for tests: it validates with node.CheckParams and its
// Execute returns Out.
type Fake struct {
	Def node.Definition
	Out node.Values
}

func (f Fake) Definition() node.Definition { return f.Def }

func (f Fake) Validate(params node.Values) []node.FieldError {
	return node.CheckParams(f.Def, params)
}

func (f Fake) Execute(context.Context, node.Input) (node.Values, error) { return f.Out, nil }

// Reaction returns a valid reaction of the service "fake" named name, with one
// required parameter "to" and the published key "id".
func Reaction(name string) Fake {
	return Fake{Def: node.Definition{
		Type:        "fake." + name,
		Kind:        node.KindReaction,
		Name:        name,
		Description: "A reaction that exists only in tests.",
		Params:      []node.Param{{Name: "to", Type: node.TypeString, Required: true}},
		Keys:        []string{"id"},
	}}
}

// Registry holds a trigger fake.opened (keys author and subject), a reaction
// fake.send (required parameter "to", key id) and a condition fake.equals
// (optional parameter "left", key result), all of the service "fake".
func Registry(t testing.TB) *node.Registry {
	t.Helper()
	opened := Reaction("opened")
	opened.Def.Kind, opened.Def.Detection, opened.Def.Params = node.KindAction, node.DetectionWebhook, nil
	opened.Def.Keys = []string{"author", "subject"}
	equals := Reaction("equals")
	equals.Def.Kind, equals.Def.Keys = node.KindCondition, []string{node.ResultKey}
	equals.Def.Params = []node.Param{{Name: "left", Type: node.TypeString}}
	r, err := node.NewRegistry(
		[]node.Service{{ID: "fake", Name: "Fake", Description: "Exists only in tests.", Auth: node.AuthNone}},
		[]node.Node{opened, Reaction("send"), equals},
	)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// OAuth2Registry is Registry with two more services, "secure" and "vault",
// that hold the same nodes and need the user to connect them.
func OAuth2Registry(t testing.TB) *node.Registry {
	t.Helper()
	fake := Registry(t)
	services, nodes := fake.Services(), fake.Nodes()
	for _, id := range []string{"secure", "vault"} {
		services = append(services, node.Service{ID: id, Name: id, Description: "Exists only in tests.", Auth: node.AuthOAuth2})
		for _, n := range fake.Nodes() {
			d := n.Definition()
			_, name, _ := strings.Cut(d.Type, ".")
			d.Type = id + "." + name
			nodes = append(nodes, Fake{Def: d})
		}
	}
	r, err := node.NewRegistry(services, nodes)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Watcher is a trigger whose parameter source says what Watch answers:
// "repo-<id>" is watched as the resource <id> of the subscription "inst",
// "hidden" may not be watched, "slow" answers once its context is done, and
// anything else fails as a service that answers 503. It refuses any token but
// Token, and counts in Calls the calls that reach the service, after a token
// was given.
type Watcher struct {
	Fake
	Token string
	Calls *atomic.Int32
}

func (w Watcher) Watch(ctx context.Context, in node.Input) (node.Watch, error) {
	if in.Token == nil {
		return node.Watch{}, errors.New("no token")
	}
	token, err := in.Token(ctx)
	if err != nil {
		return node.Watch{}, err // as a connector does: the service is not called
	}
	w.Calls.Add(1)
	if token != w.Token {
		return node.Watch{}, errors.New("the service refused the token")
	}
	source, _ := in.Params["source"].(string)
	switch {
	case strings.HasPrefix(source, "repo-"):
		return node.Watch{Subscription: "inst", Resource: strings.TrimPrefix(source, "repo-")}, nil
	case source == "hidden":
		return node.Watch{}, fmt.Errorf("%w: %w", node.ErrNotWatchable, node.FieldError{Param: "source", Message: "not visible"})
	case source == "slow":
		<-ctx.Done()
		return node.Watch{}, ctx.Err()
	}
	return node.Watch{}, errors.New("the service answered 503")
}

// WatchRegistry is OAuth2Registry with the trigger secure.watched (required
// parameter source, key author), a Watcher that accepts token. It returns the
// calls of that Watcher too.
func WatchRegistry(t testing.TB, token string) (*node.Registry, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	trigger := Watcher{Token: token, Calls: calls, Fake: Fake{Def: node.Definition{
		Type: "secure.watched", Kind: node.KindAction, Name: "watched", Description: "A trigger that exists only in tests.",
		Params: []node.Param{{Name: "source", Type: node.TypeString, Required: true}}, Keys: []string{"author"},
		Detection: node.DetectionWebhook,
	}}}
	base := OAuth2Registry(t)
	r, err := node.NewRegistry(base.Services(), append(base.Nodes(), trigger))
	if err != nil {
		t.Fatal(err)
	}
	return r, calls
}

// LimitedClient returns the shared HTTP client of the process with a request
// limit a test can wait for.
func LimitedClient(request time.Duration) *http.Client {
	return httpclient.New(httpclient.Limits{Connect: time.Second, Request: request})
}

// WantNamedLimit fails unless err, the failure of a node of service, names the
// service and the request limit that was reached with its variable, is still a
// deadline for the code that checks it, and holds none of secrets.
func WantNamedLimit(t testing.TB, err error, service string, limit time.Duration, secrets ...string) {
	t.Helper()
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want one wrapping context.DeadlineExceeded", err)
	}
	for _, want := range []string{service, "no complete answer within " + limit.String(), httpclient.EnvRequest} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not hold %q", err, want)
		}
	}
	for _, secret := range secrets {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error holds a secret: %v", err)
		}
	}
}
