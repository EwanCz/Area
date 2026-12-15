package node_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

var fakeService = node.Service{ID: "fake", Name: "Fake", Description: "Exists only in tests.", Auth: node.AuthNone}

func types(nodes []node.Node) []string {
	var got []string
	for _, n := range nodes {
		got = append(got, n.Definition().Type)
	}
	return got
}

func TestEmptyRegistryAnswersNothing(t *testing.T) {
	r, err := node.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := r.Nodes(); len(n) != 0 {
		t.Errorf("Nodes() = %v, want none", types(n))
	}
	if _, err := r.Node("fake.send"); !errors.Is(err, node.ErrUnknownType) {
		t.Errorf("Node() error = %v, want ErrUnknownType", err)
	}
	if s := r.Services(); len(s) != 0 {
		t.Errorf("Services() = %v, want none", s)
	}
	if s, ok := r.Service("fake"); ok {
		t.Errorf("Service(fake) = %v, want none", s)
	}
}

func TestRegistryKeepsTheServices(t *testing.T) {
	other := node.Service{ID: "other", Name: "Other", Description: "Another test service.", Auth: node.AuthOAuth2}
	r, err := node.NewRegistry([]node.Service{other, fakeService}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := r.Services(), []node.Service{fakeService, other}; !slices.Equal(got, want) {
		t.Errorf("Services() = %v, want %v (sorted by id)", got, want)
	}
	if got, ok := r.Service("other"); !ok || got != other {
		t.Errorf("Service(other) = %v, %v; want %v", got, ok, other)
	}
	if got, ok := r.Service("nope"); ok {
		t.Errorf("Service(nope) = %v, want none", got)
	}
}

func TestRegistryFindsAndListsTheNodes(t *testing.T) {
	other := node.Service{ID: "other", Name: "Other", Description: "Another test service.", Auth: node.AuthOAuth2}
	ping := nodetest.Reaction("ping")
	ping.Def.Type = "other.ping"
	r, err := node.NewRegistry([]node.Service{fakeService, other},
		[]node.Node{nodetest.Reaction("send"), ping, nodetest.Reaction("archive")})
	if err != nil {
		t.Fatal(err)
	}

	n, err := r.Node("fake.send")
	if err != nil || n.Definition().Type != "fake.send" {
		t.Errorf("Node(fake.send) = %v, %v", n, err)
	}
	if got, want := strings.Join(types(r.Nodes()), " "), "fake.archive fake.send other.ping"; got != want {
		t.Errorf("Nodes() = %s, want %s", got, want)
	}
	if got, want := strings.Join(types(r.ServiceNodes("fake")), " "), "fake.archive fake.send"; got != want {
		t.Errorf("ServiceNodes(fake) = %s, want %s", got, want)
	}
	if got := r.ServiceNodes("nope"); len(got) != 0 {
		t.Errorf("ServiceNodes(nope) = %v, want none", types(got))
	}
}

// A node calls its service with the client of its input; without one it
// would reach for http.DefaultClient, which has no limit.
func TestRegistryRefusesAnInputWithoutTheSharedHTTPClient(t *testing.T) {
	send := nodetest.Reaction("send")
	r, err := node.NewRegistry([]node.Service{fakeService}, []node.Node{send})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Input(send, node.Values{}, nil, nil, nil); err == nil || !strings.Contains(err.Error(), `service "fake": no HTTP client`) {
		t.Errorf("Input() without a client: error = %v, want one naming the service and the client", err)
	}
	client := &http.Client{}
	if in, err := r.Input(send, node.Values{}, client, nil, nil); err != nil || in.HTTP != client {
		t.Errorf("Input() with a client = %+v, %v; want the client handed to the node", in, err)
	}
}

func TestNewRegistryRefusesToStart(t *testing.T) {
	broken := nodetest.Reaction("send")
	broken.Def.Kind = "loop"
	cases := map[string]struct {
		services []node.Service
		nodes    []node.Node
		want     string
	}{
		"same node type twice":   {[]node.Service{fakeService}, []node.Node{nodetest.Reaction("send"), nodetest.Reaction("send")}, `node type "fake.send" is registered twice`},
		"same service twice":     {[]node.Service{fakeService, fakeService}, nil, `service "fake" is registered twice`},
		"service not registered": {nil, []node.Node{nodetest.Reaction("send")}, `service "fake" is not registered`},
		"node failing Check":     {[]node.Service{fakeService}, []node.Node{broken}, `kind "loop"`},
		"unknown auth mode":      {[]node.Service{{ID: "x", Name: "X", Description: "X.", Auth: "basic"}}, nil, `unknown auth mode "basic"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r, err := node.NewRegistry(c.services, c.nodes)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("NewRegistry() = %v, %v; want an error containing %q", r, err, c.want)
			}
		})
	}
}
