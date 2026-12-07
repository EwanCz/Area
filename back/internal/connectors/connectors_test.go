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
