package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
)

// resolve substitutes every {{ <step id>.<key> }} in params using the values
// published by earlier steps of r. Parameters are walked in sorted key order so
// the first error is deterministic.
//
// A standalone reference ("{{ step.key }}" with no surrounding text) keeps the
// published value's native type, except for parameters declared TypeString
// which always receive text. An embedded reference is formatted into text.
// Substituted values are never re-scanned or evaluated.
func (r *run) resolve(params map[string]any, def node.Definition) (node.Values, error) {
	if params == nil {
		return nil, nil
	}
	paramTypes := make(map[string]node.ParamType, len(def.Params))
	for _, p := range def.Params {
		paramTypes[p.Name] = p.Type
	}
	out := make(node.Values, len(params))
	for _, k := range slices.Sorted(maps.Keys(params)) {
		val, err := r.resolveValue(params[k], paramTypes[k] == node.TypeString)
		if err != nil {
			return nil, fmt.Errorf("parameter %q: %w", k, err)
		}
		out[k] = val
	}
	return out, nil
}

func (r *run) resolveValue(v any, asText bool) (any, error) {
	switch v := v.(type) {
	case string:
		if ref, ok := node.StandaloneReference(v); ok {
			val, err := r.lookup(ref)
			if err != nil {
				return nil, err
			}
			if asText {
				return formatValue(val)
			}
			return cloneValue(val), nil
		}
		return node.ReplaceReferences(v, func(ref node.Reference) (string, error) {
			val, err := r.lookup(ref)
			if err != nil {
				return "", err
			}
			return formatValue(val)
		})
	case map[string]any:
		if v == nil {
			return nil, nil
		}
		out := make(map[string]any, len(v))
		for _, k := range slices.Sorted(maps.Keys(v)) {
			val, err := r.resolveValue(v[k], false)
			if err != nil {
				return nil, err
			}
			out[k] = val
		}
		return out, nil
	case []any:
		if v == nil {
			return nil, nil
		}
		out := make([]any, len(v))
		for i, elem := range v {
			val, err := r.resolveValue(elem, false)
			if err != nil {
				return nil, err
			}
			out[i] = val
		}
		return out, nil
	default:
		return v, nil
	}
}

func (r *run) lookup(ref node.Reference) (any, error) {
	step, key, ok := node.ParseReference(ref.Body)
	if !ok {
		return nil, fmt.Errorf("%s: %w", ref.Text, ErrInvalidReference)
	}
	keys, ok := r.published[step]
	if !ok {
		return nil, fmt.Errorf("%s: %w", ref.Text, ErrMissingValue)
	}
	val, ok := keys[key]
	if !ok || val == nil {
		return nil, fmt.Errorf("%s: %w", ref.Text, ErrMissingValue)
	}
	return val, nil
}

// formatValue writes v as plain text: strings verbatim, every other JSON value
// as compact JSON without HTML escaping.
func formatValue(v any) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("formatting value: %w", err)
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// cloneValue returns a defensive deep copy of JSON-shaped maps and slices so a
// node mutating its parameters cannot alter what an earlier step published.
func cloneValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		if v == nil {
			return nil
		}
		out := make(map[string]any, len(v))
		for k, elem := range v {
			out[k] = cloneValue(elem)
		}
		return out
	case []any:
		if v == nil {
			return nil
		}
		out := make([]any, len(v))
		for i, elem := range v {
			out[i] = cloneValue(elem)
		}
		return out
	default:
		return v
	}
}
