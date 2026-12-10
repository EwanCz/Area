package workflows_test

import (
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

func TestOAuth2ServicesAreThoseOfEveryStep(t *testing.T) {
	t.Parallel()
	r := nodetest.OAuth2Registry(t)
	cases := map[string]struct {
		change func(*workflows.Definition)
		want   []string
	}{
		"none":                 {func(*workflows.Definition) {}, nil},
		"no condition":         {func(d *workflows.Definition) { d.Condition = nil }, nil},
		"the trigger only":     {func(d *workflows.Definition) { d.Trigger.Type = "secure.opened" }, []string{"secure"}},
		"a reaction":           {func(d *workflows.Definition) { d.Reactions[1].Type = "secure.send" }, []string{"secure"}},
		"the condition":        {func(d *workflows.Definition) { d.Condition.Type = "secure.equals" }, []string{"secure"}},
		"the then branch":      {func(d *workflows.Definition) { d.Condition.Then[0].Type = "secure.send" }, []string{"secure"}},
		"the else branch":      {func(d *workflows.Definition) { d.Condition.Else[0].Type = "secure.send" }, []string{"secure"}},
		"an unknown node type": {func(d *workflows.Definition) { d.Reactions[0].Type = "secure.removed" }, nil},
		"an unknown service":   {func(d *workflows.Definition) { d.Reactions[0].Type = "nope.send" }, nil},
		"the same service twice": {func(d *workflows.Definition) {
			d.Trigger.Type, d.Reactions[0].Type = "secure.opened", "secure.send"
		}, []string{"secure"}},
		"two services, sorted": {func(d *workflows.Definition) {
			d.Trigger.Type, d.Condition.Else[0].Type = "vault.opened", "secure.send"
		}, []string{"secure", "vault"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := full()
			c.change(&d)
			if got := d.OAuth2Services(r); !slices.Equal(got, c.want) {
				t.Errorf("OAuth2Services() = %v, want %v", got, c.want)
			}
		})
	}
}
