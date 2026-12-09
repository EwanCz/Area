package node

import (
	"slices"
	"strings"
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
