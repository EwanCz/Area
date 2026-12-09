package node

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

var (
	typePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// Check returns every rule d breaks, joined, or nil. The registry refuses to
// start with a definition that fails it, so a broken node is caught at boot.
func Check(d Definition) error {
	var errs []error
	if !typePattern.MatchString(d.Type) {
		errs = append(errs, fmt.Errorf("type %q is not <service>.<name> in lowercase", d.Type))
	}
	switch d.Kind {
	case KindAction:
		if d.Detection != DetectionWebhook && d.Detection != DetectionPolling {
			errs = append(errs, fmt.Errorf("a trigger detects by %q or %q, not %q", DetectionWebhook, DetectionPolling, d.Detection))
		}
	case KindReaction, KindCondition:
		if d.Detection != "" {
			errs = append(errs, fmt.Errorf("only a trigger has a detection, not a %s", d.Kind))
		}
	default:
		errs = append(errs, fmt.Errorf("kind %q is not action, reaction or condition", d.Kind))
	}
	if d.Kind == KindCondition && !slices.Contains(d.Keys, ResultKey) {
		errs = append(errs, fmt.Errorf("a condition publishes the key %q", ResultKey))
	}
	if d.Name == "" || d.Description == "" {
		errs = append(errs, errors.New("name and description are required"))
	}
	names := make([]string, len(d.Params))
	for i, p := range d.Params {
		names[i] = p.Name
		if !slices.Contains([]ParamType{TypeString, TypeNumber, TypeBoolean, TypeAny}, p.Type) {
			errs = append(errs, fmt.Errorf("parameter %q has the unknown type %q", p.Name, p.Type))
		}
	}
	errs = append(errs, checkNames("parameter", names)...)
	errs = append(errs, checkNames("key", d.Keys)...)
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("node %q: %w", d.Type, errors.Join(errs...))
}

// checkNames refuses a name that is not lowercase letters, digits and _, and a
// name given twice; what says what is named, in the messages.
func checkNames(what string, names []string) []error {
	var errs []error
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		switch {
		case !namePattern.MatchString(n):
			errs = append(errs, fmt.Errorf("%s %q is not lowercase letters, digits and _", what, n))
		case seen[n]:
			errs = append(errs, fmt.Errorf("%s %q is declared twice", what, n))
		}
		seen[n] = true
	}
	return errs
}

// Missing reports whether params gives no usable value for name: the key is
// absent, null or an empty string. Zero and false are values.
func Missing(params Values, name string) bool {
	v, ok := params[name]
	return !ok || v == nil || v == ""
}

// CheckParams refuses a parameter d does not declare and a required parameter
// that is missing or empty, sorted by parameter. A node's Validate calls it
// first, then adds its own rules. Types are not checked here: a value may still
// be a {{ }} reference, resolved only when the run starts.
func CheckParams(d Definition, params Values) []FieldError {
	var errs []FieldError
	declared := make(map[string]bool, len(d.Params))
	for _, p := range d.Params {
		declared[p.Name] = true
		if p.Required && Missing(params, p.Name) {
			errs = append(errs, FieldError{Param: p.Name, Message: "is required"})
		}
	}
	for name := range params {
		if !declared[name] {
			errs = append(errs, FieldError{Param: name, Message: "is not a parameter of " + d.Type})
		}
	}
	slices.SortFunc(errs, func(a, b FieldError) int { return cmp.Compare(a.Param, b.Param) })
	return errs
}
