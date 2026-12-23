package node_test

import (
	"reflect"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
)

func TestHasNUL(t *testing.T) {
	tests := map[string]struct {
		value any
		want  bool
	}{
		"nothing":          {nil, false},
		"empty values":     {node.Values{}, false},
		"clean nested":     {node.Values{"a": []any{map[string]any{"b": "c"}, 1.0, true}}, false},
		"a string":         {"a\x00b", true},
		"a value":          {node.Values{"a": "\x00"}, true},
		"a key":            {node.Values{"\x00": "a"}, true},
		"nested in a list": {map[string]any{"a": []any{map[string]any{"b": "\x00"}}}, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := node.HasNUL(tt.value); got != tt.want {
				t.Fatalf("HasNUL(%#v) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestWithoutNUL(t *testing.T) {
	tests := map[string]struct {
		value, want any
	}{
		"nothing":          {nil, nil},
		"a number":         {1.0, 1.0},
		"clean nested":     {node.Values{"a": []any{map[string]any{"b": "c"}, true}}, node.Values{"a": []any{map[string]any{"b": "c"}, true}}},
		"a string":         {"a\x00b\x00", "a�b�"},
		"a value":          {node.Values{"a": "\x00"}, node.Values{"a": "�"}},
		"a key":            {node.Values{"\x00": "a"}, node.Values{"�": "a"}},
		"nested in a list": {map[string]any{"a": []any{map[string]any{"b": "\x00"}}}, map[string]any{"a": []any{map[string]any{"b": "�"}}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := node.WithoutNUL(tt.value)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("WithoutNUL(%#v) = %#v, want %#v", tt.value, got, tt.want)
			}
			if node.HasNUL(got) {
				t.Fatalf("WithoutNUL(%#v) still holds U+0000", tt.value)
			}
		})
	}
}

func TestPublishedTextCutsAtTheBoundAndCleansNUL(t *testing.T) {
	tests := map[string]struct {
		in   string
		max  int
		want string
	}{
		"empty":                   {"", 3, ""},
		"one character under":     {"ab", 3, "ab"},
		"exactly the bound":       {"abc", 3, "abc"},
		"one character over":      {"abcd", 3, "abc"},
		"counts characters":       {"éééé", 3, "ééé"},
		"cleans U+0000":           {"a\x00b", 3, "a�b"},
		"cuts before cleaning it": {"ab\x00cd", 3, "ab�"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := node.PublishedText(tt.in, tt.max); got != tt.want {
				t.Fatalf("node.PublishedText(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
		})
	}
}
