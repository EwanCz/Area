package engine

import (
	"context"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// echo is a reaction that only this file defines: it publishes the text it
// is given under the key "echoed".
type echo struct{ calls int }

func (e *echo) Definition() node.Definition {
	return node.Definition{
		Type:        "probe.echo",
		Kind:        node.KindReaction,
		Name:        "Echo",
		Description: "Exists only in this test.",
		Params:      []node.Param{{Name: "text", Type: node.TypeString, Required: true}},
		Keys:        []string{"echoed"},
	}
}

func (e *echo) Validate(params node.Values) []node.FieldError {
	return node.CheckParams(e.Definition(), params)
}

func (e *echo) Execute(_ context.Context, in node.Input) (node.Values, error) {
	e.calls++
	return node.Values{"echoed": in.Params["text"]}, nil
}

// probeRegistry holds the service "probe", which nothing outside this file
// knows: a trigger probe.started (key "subject") and the reaction e.
func probeRegistry(t *testing.T, e *echo) *node.Registry {
	t.Helper()
	started := nodetest.Fake{Def: node.Definition{
		Type:        "probe.started",
		Kind:        node.KindAction,
		Detection:   node.DetectionWebhook,
		Name:        "Started",
		Description: "Exists only in this test.",
		Keys:        []string{"subject"},
	}}
	r, err := node.NewRegistry(
		[]node.Service{{ID: "probe", Name: "Probe", Description: "Exists only in this test.", Auth: node.AuthNone}},
		[]node.Node{started, e},
	)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func probeWorkflow(params map[string]any) workflows.Definition {
	return workflows.Definition{
		Trigger:   workflows.Step{ID: "start", Type: "probe.started"},
		Reactions: []workflows.Step{{ID: "say", Type: "probe.echo", Params: params}},
	}
}

func TestANodeTypeOnlyATestDefinesIsSavedAndRun(t *testing.T) {
	e := &echo{}
	r := probeRegistry(t, e)
	def := probeWorkflow(map[string]any{"text": "hello"})

	if problems := workflows.Validate(def, r); problems != nil {
		t.Fatalf("Validate refused the workflow: %+v", problems)
	}
	res := (&Engine{Registry: r}).Run(t.Context(), bob, def, node.Values{"subject": "a pull request"})

	if res.Status != StatusSucceeded || res.Err != nil {
		t.Fatalf("status %q, err %v; want succeeded", res.Status, res.Err)
	}
	if e.calls != 1 {
		t.Errorf("the reaction ran %d times, want 1", e.calls)
	}
	if got := ids(res); !slices.Equal(got, []string{"start", "say"}) {
		t.Errorf("steps %v, want [start say]", got)
	}
	if got := res.Steps[1].Keys["echoed"]; got != "hello" {
		t.Errorf("published echoed = %v, want hello", got)
	}
}

func TestANodeTypeOnlyATestDefinesIsRefusedOnSaveWithItsStepAndField(t *testing.T) {
	r := probeRegistry(t, &echo{})
	for name, tt := range map[string]struct {
		params map[string]any
		want   workflows.Problem // Message is not compared
	}{
		"its required parameter missing": {
			params: map[string]any{},
			want:   workflows.Problem{Step: "say", Param: "text"},
		},
		"a number where it wants a string": {
			params: map[string]any{"text": 42.0},
			want:   workflows.Problem{Step: "say", Param: "text"},
		},
		"a reference to a key its trigger does not publish": {
			params: map[string]any{"text": "{{ start.author }}"},
			want:   workflows.Problem{Step: "say", Param: "text"},
		},
		"a reference to a step that does not exist": {
			params: map[string]any{"text": "{{ nobody.subject }}"},
			want:   workflows.Problem{Step: "say", Param: "text"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			problems := workflows.Validate(probeWorkflow(tt.params), r)
			if len(problems) != 1 {
				t.Fatalf("problems %+v, want exactly one on %s.%s", problems, tt.want.Step, tt.want.Param)
			}
			if got := problems[0]; got.Step != tt.want.Step || got.Param != tt.want.Param || got.Message == "" {
				t.Errorf("problem %+v, want step %q, param %q and a message", got, tt.want.Step, tt.want.Param)
			}
		})
	}
}
