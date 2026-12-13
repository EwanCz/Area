package connectors

import (
	"maps"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

func TestEveryRegisteredNodeKeepsTheContract(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range r.Nodes() {
		t.Run(n.Definition().Type, func(t *testing.T) { nodetest.Conformance(t, n) })
	}
}

func TestRegistryHoldsTheCondition(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("core.condition")
	if err != nil {
		t.Fatal(err)
	}
	if got := n.Definition().Service(); got != "core" {
		t.Errorf("service = %q, want core", got)
	}
	if _, ok := r.Service("core"); !ok {
		t.Error("the service core is not registered")
	}
}

func TestRegistryHoldsTheGmailReaction(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("gmail.send_email")
	if err != nil {
		t.Fatal(err)
	}
	if d := n.Definition(); d.Kind != node.KindReaction || d.Service() != "gmail" {
		t.Errorf("gmail.send_email is a %s of %q, want a reaction of gmail", d.Kind, d.Service())
	}
}

// A service users connect but that is not registered is missing from
// about.json, so no client offers to connect it, and the reverse offers one
// that always fails.
func TestTheServicesUsersConnectAreTheOnesRegisteredWithOAuth2(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	var registered []string
	for _, s := range r.Services() {
		if s.Auth == node.AuthOAuth2 {
			registered = append(registered, s.ID)
		}
	}
	everythingSet := func(string) string { return "set" }
	connectable := slices.Sorted(maps.Keys(OAuth2Configs(everythingSet)))
	if len(registered) == 0 || !slices.Equal(registered, connectable) {
		t.Errorf("registered with OAuth2: %v, connectable: %v, want the same services", registered, connectable)
	}
}
