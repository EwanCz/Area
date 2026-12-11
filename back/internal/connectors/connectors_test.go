package connectors

import (
	"testing"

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
