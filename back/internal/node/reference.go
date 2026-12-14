package node

import (
	"regexp"
	"strings"
)

var (
	// referencePattern finds every {{ … }} of a text, newlines included, the
	// shortest first.
	referencePattern = regexp.MustCompile(`(?s)\{\{(.*?)\}\}`)
	// referenceBody reads what stands inside a {{ … }}: <step id>.<key>, on one
	// line.
	referenceBody = regexp.MustCompile(`^[ \t]*([a-z][a-z0-9_]*)\.([a-z][a-z0-9_]*)[ \t]*$`)
)

// Reference is one {{ … }} of a parameter: Text is the whole match, Body what
// stands between the braces, which the save-time validation requires to be
// <step id>.<key>.
type Reference struct {
	Text string
	Body string
}

// References returns every {{ … }} of text, in order.
func References(text string) []Reference {
	matches := referencePattern.FindAllStringSubmatch(text, -1)
	refs := make([]Reference, len(matches))
	for i, m := range matches {
		refs[i] = Reference{Text: m[0], Body: m[1]}
	}
	return refs
}

// HasReference reports whether text holds a {{ … }}, whose value is known only
// when the run starts: a node's Validate skips the checks of a literal value
// on such a text.
func HasReference(text string) bool { return len(References(text)) > 0 }

// ParseReference splits the body of a {{ <step id>.<key> }} reference,
// allowing surrounding spaces. It returns ok == false for any other form.
func ParseReference(body string) (step, key string, ok bool) {
	parts := referenceBody.FindStringSubmatch(body)
	if parts == nil {
		return "", "", false
	}
	return parts[1], parts[2], true
}

// StandaloneReference reports whether text is a single {{ … }} with no text
// around it, and returns that reference.
func StandaloneReference(text string) (Reference, bool) {
	locs := referencePattern.FindAllStringSubmatchIndex(text, 2)
	if len(locs) != 1 || locs[0][0] != 0 || locs[0][1] != len(text) {
		return Reference{}, false
	}
	return Reference{Text: text, Body: text[locs[0][2]:locs[0][3]]}, true
}

// ReplaceReferences replaces every {{ … }} of text in one left-to-right pass,
// calling replace once per match. The text replace returns is copied verbatim
// and never scanned again, so a value holding {{ … }} stays plain text.
func ReplaceReferences(text string, replace func(Reference) (string, error)) (string, error) {
	locs := referencePattern.FindAllStringSubmatchIndex(text, -1)
	if len(locs) == 0 {
		return text, nil
	}
	var b strings.Builder
	pos := 0
	for _, loc := range locs {
		b.WriteString(text[pos:loc[0]])
		ref := Reference{Text: text[loc[0]:loc[1]], Body: text[loc[2]:loc[3]]}
		val, err := replace(ref)
		if err != nil {
			return "", err
		}
		b.WriteString(val)
		pos = loc[1]
	}
	b.WriteString(text[pos:])
	return b.String(), nil
}
