package connectors

import (
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

var (
	fakeService  = node.Service{ID: "fake", Name: "Fake", Description: "Exists only in tests.", Auth: node.AuthNone}
	otherService = node.Service{ID: "other", Name: "Other", Description: "Another test service.", Auth: node.AuthNone}
)

func fakeProvider() provider.Provider {
	return provider.Provider{Service: fakeService, Nodes: []node.Node{nodetest.Reaction("send"), nodetest.Reaction("notify")}}
}

func otherProvider() provider.Provider {
	other := nodetest.Reaction("send")
	other.Def.Type = "other.send"
	return provider.Provider{Service: otherService, Nodes: []node.Node{other}}
}

func nodeTypes(r *node.Registry) []string {
	var types []string
	for _, n := range r.Nodes() {
		types = append(types, n.Definition().Type)
	}
	return types
}

// The services and node types of the build before the providers: the list
// every provider of the list adds up to.
func TestRegistryHoldsTheServicesAndNodeTypesOfTheProviders(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	var services []string
	for _, s := range r.Services() {
		services = append(services, s.ID)
	}
	if want := []string{"core", "discord", "github", "gmail"}; !slices.Equal(services, want) {
		t.Errorf("services = %v, want %v", services, want)
	}
	want := []string{
		"core.condition", "discord.post_message",
		"github.comment_pull_request", "github.create_issue", "github.issue_opened", "github.pull_request_opened",
		"gmail.email_received", "gmail.send_email",
	}
	if got := nodeTypes(r); !slices.Equal(got, want) {
		t.Errorf("node types = %v, want %v", got, want)
	}
}

// A provider declares only nodes of its own service.
func TestEveryProviderHoldsOnlyNodesOfItsService(t *testing.T) {
	for _, p := range providers {
		for _, n := range p.Nodes {
			if got := n.Definition().Service(); got != p.Service.ID {
				t.Errorf("provider %q holds %q, a node of the service %q", p.Service.ID, n.Definition().Type, got)
			}
		}
	}
}

func TestRegistryOfNoProviderIsEmpty(t *testing.T) {
	for name, list := range map[string][]provider.Provider{"nil": nil, "empty": {}} {
		r, err := registryOf(list)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(r.Services()) != 0 || len(r.Nodes()) != 0 {
			t.Errorf("%s: services %v, nodes %v; want none", name, r.Services(), nodeTypes(r))
		}
	}
}

func TestRegistryOfAProviderWithoutNodesKeepsItsService(t *testing.T) {
	r, err := registryOf([]provider.Provider{{Service: fakeService}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Service("fake"); !ok || len(r.Nodes()) != 0 {
		t.Errorf("Service(fake) found = %v, nodes = %v; want the service and no node", ok, nodeTypes(r))
	}
}

// Two providers of the same service id stop the start-up, and the error
// carries every other problem found with it.
func TestRegistryRefusesTwoProvidersOfTheSameService(t *testing.T) {
	twin := provider.Provider{Service: fakeService}
	brokenNode := nodetest.Reaction("send")
	brokenNode.Def.Type = "nowhere.send"
	list := []provider.Provider{fakeProvider(), twin, {Service: otherService, Nodes: []node.Node{brokenNode}}}
	_, err := registryOf(list)
	if err == nil {
		t.Fatal("registryOf accepted two providers of the service fake")
	}
	for _, want := range []string{`service "fake" is registered twice`, `node "nowhere.send": service "nowhere" is not registered`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to hold %q", err, want)
		}
	}
}

// A node whose service no provider declares stops the start-up, even when
// another provider holds it among its own.
func TestRegistryRefusesANodeOfAServiceNoProviderDeclares(t *testing.T) {
	stray := nodetest.Reaction("send")
	stray.Def.Type = "ghost.send"
	list := []provider.Provider{{Service: fakeService, Nodes: []node.Node{stray}}}
	_, err := registryOf(list)
	if err == nil || !strings.Contains(err.Error(), `node "ghost.send": service "ghost" is not registered`) {
		t.Errorf("error = %v, want the node ghost.send refused for its undeclared service", err)
	}
}

// The registry sorts by id: the order of the list changes nothing.
func TestRegistryDoesNotDependOnTheOrderOfTheProviders(t *testing.T) {
	forward, err := registryOf([]provider.Provider{fakeProvider(), otherProvider()})
	if err != nil {
		t.Fatal(err)
	}
	backward, err := registryOf([]provider.Provider{otherProvider(), fakeProvider()})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(forward.Services(), backward.Services()) {
		t.Errorf("services = %v, then %v", forward.Services(), backward.Services())
	}
	if got, want := nodeTypes(backward), []string{"fake.notify", "fake.send", "other.send"}; !slices.Equal(got, want) || !slices.Equal(nodeTypes(forward), want) {
		t.Errorf("node types = %v, then %v; want %v both times", nodeTypes(forward), got, want)
	}
}

// Flattening reads the providers it is given and keeps them as they are.
func TestFlattenKeepsEveryServiceAndNode(t *testing.T) {
	services, nodes := flatten([]provider.Provider{fakeProvider(), otherProvider()})
	if !slices.Equal(services, []node.Service{fakeService, otherService}) || len(nodes) != 3 {
		t.Errorf("services = %v, %d nodes; want fake and other, 3 nodes", services, len(nodes))
	}
}
