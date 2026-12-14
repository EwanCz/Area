// Package nodetest helps test node types: Conformance checks a node keeps the
// contract of package node, and Fake is a node type that exists only in tests.
// Only tests import it.
package nodetest

import (
	"context"
	"strings"
	"testing"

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
