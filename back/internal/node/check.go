package node

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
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
		if !p.Type.Valid() {
			errs = append(errs, fmt.Errorf("parameter %q has the unknown type %q", p.Name, p.Type))
		}
		errs = append(errs, checkOptions(p)...)
		if p.Picker != "" && p.Type != TypeString {
			errs = append(errs, fmt.Errorf("parameter %q has the picker %q but is of type %q, not %q", p.Name, p.Picker, p.Type, TypeString))
		}
	}
	errs = append(errs, checkNames("parameter", names)...)
	errs = append(errs, checkNames("key", d.Keys)...)
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("node %q: %w", d.Type, errors.Join(errs...))
}

// checkOptions refuses options on a parameter that is not a string, and an
// option that is empty or given twice.
func checkOptions(p Param) []error {
	if p.Options == nil {
		return nil
	}
	var errs []error
	if p.Type != TypeString {
		errs = append(errs, fmt.Errorf("parameter %q lists options but is of type %q, not %q", p.Name, p.Type, TypeString))
	}
	if len(p.Options) == 0 {
		errs = append(errs, fmt.Errorf("parameter %q lists no option: leave Options nil for free text", p.Name))
	}
	notEmpty := func(o string) string {
		if o == "" {
			return "is empty"
		}
		return ""
	}
	return append(errs, checkDistinct(fmt.Sprintf("parameter %q: option", p.Name), p.Options, notEmpty)...)
}

// checkNames refuses a name that is not lowercase letters, digits and _, and a
// name given twice; what says what is named, in the messages.
func checkNames(what string, names []string) []error {
	return checkDistinct(what, names, func(n string) string {
		if !namePattern.MatchString(n) {
			return "is not lowercase letters, digits and _"
		}
		return ""
	})
}

// checkDistinct refuses an item for which wrong says why, and an item given
// twice; what names the items, in the messages.
func checkDistinct(what string, items []string, wrong func(string) string) []error {
	var errs []error
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if why := wrong(item); why != "" {
			errs = append(errs, fmt.Errorf("%s %q %s", what, item, why))
		} else if seen[item] {
			errs = append(errs, fmt.Errorf("%s %q is declared twice", what, item))
		}
		seen[item] = true
	}
	return errs
}

// Missing reports whether params gives no usable value for name: the key is
// absent, null or an empty string. Zero and false are values.
func Missing(params Values, name string) bool {
	v, ok := params[name]
	return !ok || v == nil || v == ""
}

// CheckParams refuses a parameter d does not declare, a required parameter
// that is missing or empty, a value of a type its parameter does not accept,
// and a value that is not one of its parameter's Options, sorted by parameter.
// A node's Validate calls it first, then adds its own rules. A string fits
// every type: it may still be a {{ }} reference, resolved only when the run
// starts. A number or a boolean never is one, so it must match the declared
// type. A parameter with Options takes one of them as written, never a
// reference, so what the run receives is known at save time.
func CheckParams(d Definition, params Values) []FieldError {
	var errs []FieldError
	declared := make(map[string]bool, len(d.Params))
	for _, p := range d.Params {
		declared[p.Name] = true
		switch v := params[p.Name]; {
		case p.Required && Missing(params, p.Name):
			errs = append(errs, FieldError{Param: p.Name, Message: "is required"})
		case v == nil: // an optional parameter left out or null
		default:
			msg := wrongType(p.Type, v)
			if msg == "" {
				msg = notAnOption(p, v)
			}
			if msg != "" {
				errs = append(errs, FieldError{Param: p.Name, Message: msg})
			}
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

// notAnOption says why v is not one of the options of p, or returns "" when p
// has none or v is one of them.
func notAnOption(p Param, v any) string {
	if p.Options == nil {
		return ""
	}
	if s, ok := v.(string); ok && slices.Contains(p.Options, s) {
		return ""
	}
	return fmt.Sprintf("%v is not one of %s", v, strings.Join(p.Options, ", "))
}

// wrongType says why v does not fit a parameter of type want, or returns ""
// when it fits.
func wrongType(want ParamType, v any) string {
	got, ok := TypeOf(v)
	switch {
	case !ok:
		return "must be " + describe(want)
	case got == TypeString, want == TypeAny, got == want:
		return ""
	}
	return fmt.Sprintf("is a %s, must be %s", got, describe(want))
}

// describe names a parameter type in a message: "a number", or the three types
// TypeAny accepts.
func describe(t ParamType) string {
	if t == TypeAny {
		return "a string, a number or a boolean"
	}
	return "a " + string(t)
}
