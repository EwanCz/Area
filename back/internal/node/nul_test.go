package node_test

import (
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
