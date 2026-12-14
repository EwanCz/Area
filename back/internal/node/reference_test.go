package node_test

import (
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
)

func TestReferences(t *testing.T) {
	cases := map[string]struct {
		text string
		want []node.Reference
	}{
		"none":             {"hello", []node.Reference{}},
		"empty text":       {"", []node.Reference{}},
		"opened, unclosed": {"a{{b", []node.Reference{}},
		"one":              {"Hi {{ trigger.title }}!", []node.Reference{{"{{ trigger.title }}", " trigger.title "}}},
		"two, shortest first": {"{{a.b}} and {{ c.d }}", []node.Reference{
			{"{{a.b}}", "a.b"}, {"{{ c.d }}", " c.d "},
		}},
		"empty braces": {"{{}}", []node.Reference{{"{{}}", ""}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := node.References(c.text)
			if !slices.Equal(got, c.want) {
				t.Errorf("References(%q) = %q, want %q", c.text, got, c.want)
			}
			// HasReference agrees with References on every text: a node and
			// the save-time validation never disagree on what is a reference.
			if has := node.HasReference(c.text); has != (len(c.want) > 0) {
				t.Errorf("HasReference(%q) = %v, want %v", c.text, has, len(c.want) > 0)
			}
		})
	}
}
