package workflows

import (
	"maps"
	"slices"

	"github.com/EwanCz/Area/back/internal/node"
)

// OAuth2Services returns the services of r the user must be connected to for
// d to run, sorted: those of the trigger, the reactions, the condition and
// both its branches, since which one runs is not known beforehand. A step of
// an unknown type counts for none: it fails on its own.
func (d Definition) OAuth2Services(r *node.Registry) []string {
	steps := append([]Step{d.Trigger}, d.Reactions...)
	if c := d.Condition; c != nil {
		steps = append(steps, c.Step)
		steps = append(steps, c.Then...)
		steps = append(steps, c.Else...)
	}
	needed := map[string]bool{}
	for _, s := range steps {
		n, err := r.Node(s.Type)
		if err != nil {
			continue
		}
		if service, _ := r.Service(n.Definition().Service()); service.Auth == node.AuthOAuth2 {
			needed[service.ID] = true
		}
	}
	return slices.Sorted(maps.Keys(needed))
}
