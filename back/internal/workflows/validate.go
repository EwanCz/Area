package workflows

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/node"
)

// Problem is one rule a workflow breaks, with the step and the parameter it
// is about; Step is empty for a rule about the whole workflow.
type Problem struct {
	Step    string
	Param   string
	Message string
}

var (
	stepIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	// referencePattern finds every {{ … }} of a text; what is inside must be
	// <step id>.<key>, which referenceBody reads.
	referencePattern = regexp.MustCompile(`\{\{(.*?)\}\}`)
	referenceBody    = regexp.MustCompile(`^\s*([a-z][a-z0-9_]*)\.([a-z][a-z0-9_]*)\s*$`)
)

// scope maps the id of every step a step may reference to the keys its node
// publishes; nil keys for a step whose node is unknown, already reported.
type scope map[string]map[string]bool

// Validate returns the rules d breaks, in the order of its steps, or nil: the
// first maxProblems of them.
// The shape of Definition already rules out a chain that forks, a second
// condition field, a branch that continues and branches that merge; Validate
// adds:
//   - every step has its own id, lowercase letters, digits and _;
//   - every step's type is in r, of the kind its place needs: the trigger an
//     action, the condition a condition, every other step a reaction;
//   - no parameter holds the character U+0000, which PostgreSQL refuses;
//   - every step's parameters pass its node's Validate;
//   - every {{ <step id>.<key> }} in a parameter names a step placed before
//     it on its path (the chain, then the condition, then its own branch) and
//     a key that step's node publishes;
//   - the workflow holds at least one reaction, in the chain or a branch;
//   - one branch of the condition may be empty, not both.
func Validate(d Definition, r *node.Registry) []Problem {
	v := validator{registry: r, ids: map[string]bool{}}
	before := scope{}
	v.step(d.Trigger, node.KindAction, before)
	for _, s := range d.Reactions {
		v.step(s, node.KindReaction, before)
	}
	reactions := len(d.Reactions)
	if c := d.Condition; c != nil {
		v.step(c.Step, node.KindCondition, before)
		for _, branch := range [][]Step{c.Then, c.Else} {
			inBranch := maps.Clone(before) // a branch never sees the other one
			for _, s := range branch {
				v.step(s, node.KindReaction, inBranch)
			}
		}
		if len(c.Then) == 0 && len(c.Else) == 0 {
			v.add(c.ID, "", "a condition needs a reaction in at least one of its branches")
		}
		reactions += len(c.Then) + len(c.Else)
	}
	if reactions == 0 {
		v.add("", "", "a workflow needs at least one reaction")
	}
	return v.problems
}

// MaxNameLength is the longest name of a workflow, in characters; the table
// refuses a longer one too.
const MaxNameLength = 100

// ValidateName returns the rule name breaks, or nil: a name is 1 to
// MaxNameLength characters, without the character U+0000, which PostgreSQL
// refuses.
func ValidateName(name string) []Problem {
	switch n := utf8.RuneCountInString(name); {
	case n == 0 || n > MaxNameLength:
		return []Problem{{Param: "name", Message: fmt.Sprintf("a name is 1 to %d characters", MaxNameLength)}}
	case node.HasNUL(name):
		return []Problem{{Param: "name", Message: "holds the character U+0000, which cannot be stored"}}
	}
	return nil
}

type validator struct {
	registry *node.Registry
	ids      map[string]bool
	problems []Problem
}

// The client chooses how many rules it breaks and the names each problem
// repeats: unbounded, a request of 48 KB was answered with 769 MB.
const (
	maxProblems     = 100
	maxEchoedLength = 64 // in characters
)

// add reports a problem, unless maxProblems already are.
func (v *validator) add(step, param, message string) {
	if len(v.problems) == maxProblems {
		return
	}
	v.problems = append(v.problems, Problem{Step: shorten(step), Param: shorten(param), Message: message})
}

// shorten cuts a name the client chose to maxEchoedLength characters.
func shorten(name string) string {
	if utf8.RuneCountInString(name) <= maxEchoedLength {
		return name
	}
	return string([]rune(name)[:maxEchoedLength]) + "…"
}

// step checks s, which sits where a node of kind want is expected and may
// reference the steps of before; then it adds s to before.
func (v *validator) step(s Step, want node.Kind, before scope) {
	validID := true
	switch {
	case !stepIDPattern.MatchString(s.ID):
		v.add(s.ID, "", "a step id is lowercase letters, digits and _")
		validID = false
	case v.ids[s.ID]:
		v.add(s.ID, "", "two steps have this id")
		validID = false
	}
	v.ids[s.ID] = true
	for _, name := range slices.Sorted(maps.Keys(s.Params)) {
		if node.HasNUL(name) || node.HasNUL(s.Params[name]) {
			v.add(s.ID, name, "holds the character U+0000, which cannot be stored")
		}
		eachString(s.Params[name], func(text string) { v.references(s.ID, name, text, before) })
	}

	keys := v.node(s, want)
	if validID {
		before[s.ID] = keys
	}
}

// node checks the type and the parameters of s, and returns the keys its node
// publishes, or nil when its node is unknown or of the wrong kind.
func (v *validator) node(s Step, want node.Kind) map[string]bool {
	n, err := v.registry.Node(s.Type)
	if err != nil {
		v.add(s.ID, "", err.Error())
		return nil
	}
	d := n.Definition()
	if d.Kind != want {
		v.add(s.ID, "", fmt.Sprintf("%s is of kind %s, this place needs kind %s", s.Type, d.Kind, want))
		return nil
	}
	for _, e := range n.Validate(s.Params) {
		v.add(s.ID, e.Param, e.Message)
	}
	keys := make(map[string]bool, len(d.Keys))
	for _, k := range d.Keys {
		keys[k] = true
	}
	return keys
}

// references checks every {{ … }} of text, in the parameter param of the step
// stepID, against the steps before it.
func (v *validator) references(stepID, param, text string, before scope) {
	for _, m := range referencePattern.FindAllStringSubmatch(text, -1) {
		parts := referenceBody.FindStringSubmatch(m[1])
		if parts == nil {
			v.add(stepID, param, m[0]+" is not {{ <step id>.<key> }}")
			continue
		}
		keys, ok := before[parts[1]]
		switch {
		case !ok:
			v.add(stepID, param, fmt.Sprintf("%s: no step named %q comes before this one on its path", m[0], parts[1]))
		case keys != nil && !keys[parts[2]]:
			v.add(stepID, param, fmt.Sprintf("%s: step %q publishes no key %q", m[0], parts[1], parts[2]))
		}
	}
}

// eachString calls f on every string of v, a value as encoding/json decodes it,
// in a stable order.
func eachString(v any, f func(string)) {
	switch v := v.(type) {
	case string:
		f(v)
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			eachString(v[k], f)
		}
	case []any:
		for _, e := range v {
			eachString(e, f)
		}
	}
}
