package node

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// HasNUL reports whether v, a value as encoding/json decodes it, holds the
// character U+0000 in a string or a key. PostgreSQL refuses to store it, so
// text received from outside is checked with this before it is written.
func HasNUL(v any) bool {
	switch v := v.(type) {
	case string:
		return strings.ContainsRune(v, 0)
	case Values:
		return HasNUL(map[string]any(v))
	case map[string]any:
		for k, e := range v {
			if strings.ContainsRune(k, 0) || HasNUL(e) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, HasNUL)
	}
	return false
}

// WithoutNUL returns v, a value as encoding/json decodes it, with every
// character U+0000 of its strings and keys replaced by U+FFFD. It is for text a
// third party sent that must be kept anyway, such as what a node published: a
// check would lose it, and storing it as is would fail.
func WithoutNUL(v any) any {
	switch v := v.(type) {
	case string:
		return strings.ReplaceAll(v, "\x00", "�")
	case Values:
		return Values(WithoutNUL(map[string]any(v)).(map[string]any))
	case map[string]any:
		clean := make(map[string]any, len(v))
		for k, e := range v {
			clean[WithoutNUL(k).(string)] = WithoutNUL(e)
		}
		return clean
	case []any:
		clean := make([]any, len(v))
		for i, e := range v {
			clean[i] = WithoutNUL(e)
		}
		return clean
	}
	return v
}

// PublishedText returns s as a trigger may publish a text a third party wrote:
// cut at maxRunes characters, and cleaned of U+0000 as WithoutNUL does.
func PublishedText(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) > maxRunes {
		s = string([]rune(s)[:maxRunes])
	}
	return WithoutNUL(s).(string)
}
