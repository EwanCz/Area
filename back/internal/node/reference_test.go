package node_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
)

func TestReferences(t *testing.T) {
	cases := map[string]struct {
		text string
		want []node.Reference
	}{
		"none":                     {"hello", []node.Reference{}},
		"empty text":               {"", []node.Reference{}},
		"opened, unclosed":         {"a{{b", []node.Reference{}},
		"opened, unclosed newline": {"a{{b\nc", []node.Reference{}},
		"one":                      {"Hi {{ trigger.title }}!", []node.Reference{{"{{ trigger.title }}", " trigger.title "}}},
		"multiline closed":         {"{{ trigger.\nnumber }}", []node.Reference{{"{{ trigger.\nnumber }}", " trigger.\nnumber "}}},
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

func TestParseReference(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantStep string
		wantKey  string
		wantOK   bool
	}{
		{"plain", "trigger.title", "trigger", "title", true},
		{"with spaces", "  node_1.item_2  ", "node_1", "item_2", true},
		{"empty", "", "", "", false},
		{"no dot", "trigger", "", "", false},
		{"missing key", "trigger.", "", "", false},
		{"missing step", ".title", "", "", false},
		{"nested key", "trigger.author.login", "", "", false},
		{"interior newline", " trigger.\nnumber ", "", "", false},
		{"leading newline", "\ntrigger.number", "", "", false},
		{"uppercase", "Trigger.title", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			step, key, ok := node.ParseReference(tc.body)
			if ok != tc.wantOK || step != tc.wantStep || key != tc.wantKey {
				t.Errorf("ParseReference(%q) = (%q, %q, %v), want (%q, %q, %v)",
					tc.body, step, key, ok, tc.wantStep, tc.wantKey, tc.wantOK)
			}
		})
	}
}

func TestStandaloneReference(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		want   node.Reference
		wantOK bool
	}{
		{"exact", "{{ trigger.number }}", node.Reference{Text: "{{ trigger.number }}", Body: " trigger.number "}, true},
		{"no spaces", "{{a.b}}", node.Reference{Text: "{{a.b}}", Body: "a.b"}, true},
		{"leading text", "PR {{ trigger.number }}", node.Reference{}, false},
		{"trailing space", "{{ trigger.number }} ", node.Reference{}, false},
		{"two adjacent", "{{a.b}}{{c.d}}", node.Reference{}, false},
		{"plain text", "hello", node.Reference{}, false},
		{"empty", "", node.Reference{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := node.StandaloneReference(tc.text)
			if ok != tc.wantOK || got != tc.want {
				t.Errorf("StandaloneReference(%q) = (%+v, %v), want (%+v, %v)",
					tc.text, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestReplaceReferences(t *testing.T) {
	t.Run("does not rescan substituted text", func(t *testing.T) {
		values := map[string]string{
			"trigger.a": "{{ trigger.b }}",
			"trigger.b": "secret",
		}
		got, err := node.ReplaceReferences("first={{ trigger.a }}, second={{ trigger.b }}", func(r node.Reference) (string, error) {
			s, k, ok := node.ParseReference(r.Body)
			if !ok {
				t.Fatalf("unexpected invalid ref %q", r.Text)
			}
			return values[s+"."+k], nil
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		want := "first={{ trigger.b }}, second=secret"
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("stops on callback error", func(t *testing.T) {
		sentinel := errors.New("boom")
		calls := 0
		_, err := node.ReplaceReferences("{{ a.x }} {{ b.y }}", func(node.Reference) (string, error) {
			calls++
			return "", sentinel
		})
		if !errors.Is(err, sentinel) || calls != 1 {
			t.Errorf("got err=%v calls=%d, want sentinel and 1 call", err, calls)
		}
	})
}
