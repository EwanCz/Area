package node

import "regexp"

// referencePattern finds every {{ … }} of a text, the shortest first.
var referencePattern = regexp.MustCompile(`\{\{(.*?)\}\}`)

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
