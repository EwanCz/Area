package core

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

func run(t *testing.T, params node.Values) (bool, error) {
	t.Helper()
	out, err := Condition{}.Execute(context.Background(), node.Input{Params: params})
	if err != nil {
		return false, err
	}
	got, ok := out[node.ResultKey].(bool)
	if !ok {
		t.Fatalf("result = %#v, want a bool", out[node.ResultKey])
	}
	return got, nil
}

func cmpParams(op string, left, right any) node.Values {
	return node.Values{"left": left, "operator": op, "right": right}
}

func TestExecuteComparesAccordingToTheOperator(t *testing.T) {
	big := 1e300
	cases := []struct {
		name        string
		op          string
		left, right any
		want        bool
	}{
		{"equals strings", OpEquals, "abc", "abc", true},
		{"equals strings differ", OpEquals, "abc", "abd", false},
		{"equals empty strings", OpEquals, "", "", true},
		{"equals empty and not", OpEquals, "", "a", false},
		{"equals numbers", OpEquals, 1.5, 1.5, true},
		{"equals numbers differ", OpEquals, 1.5, 2.5, false},
		{"equals zero", OpEquals, 0.0, 0.0, true},
		{"equals large", OpEquals, big, big, true},
		{"equals bools", OpEquals, true, true, true},
		{"equals bools differ", OpEquals, true, false, false},
		{"not_equals strings", OpNotEquals, "a", "b", true},
		{"not_equals same strings", OpNotEquals, "a", "a", false},
		{"not_equals numbers", OpNotEquals, 1.0, 2.0, true},
		{"not_equals same numbers", OpNotEquals, 1.0, 1.0, false},
		{"not_equals bools", OpNotEquals, true, false, true},
		{"not_equals same bools", OpNotEquals, false, false, false},
		{"contains", OpContains, "hello world", "lo wo", true},
		{"contains absent", OpContains, "hello", "xyz", false},
		{"contains empty right", OpContains, "hello", "", true},
		{"contains both empty", OpContains, "", "", true},
		{"contains empty left", OpContains, "", "a", false},
		{"starts_with", OpStartsWith, "hello", "he", true},
		{"starts_with false", OpStartsWith, "hello", "lo", false},
		{"starts_with empty right", OpStartsWith, "hello", "", true},
		{"starts_with empty left", OpStartsWith, "", "a", false},
		{"ends_with", OpEndsWith, "hello", "lo", true},
		{"ends_with false", OpEndsWith, "hello", "he", false},
		{"ends_with empty right", OpEndsWith, "hello", "", true},
		{"ends_with empty left", OpEndsWith, "", "a", false},
		{"greater_than", OpGreaterThan, 2.0, 1.0, true},
		{"greater_than equal", OpGreaterThan, 1.0, 1.0, false},
		{"greater_than less", OpGreaterThan, 1.0, 2.0, false},
		{"greater_than negative", OpGreaterThan, -1.0, -2.0, true},
		{"greater_than zero", OpGreaterThan, 0.0, -0.5, true},
		{"greater_than fractional", OpGreaterThan, 0.3, 0.2, true},
		{"greater_than large", OpGreaterThan, big, 1.0, true},
		{"less_than", OpLessThan, 1.0, 2.0, true},
		{"less_than equal", OpLessThan, 1.0, 1.0, false},
		{"less_than greater", OpLessThan, 2.0, 1.0, false},
		{"less_than negative", OpLessThan, -2.0, -1.0, true},
		{"greater_or_equal greater", OpGreaterOrEqual, 2.0, 1.0, true},
		{"greater_or_equal equal", OpGreaterOrEqual, 1.0, 1.0, true},
		{"greater_or_equal less", OpGreaterOrEqual, 1.0, 2.0, false},
		{"greater_or_equal zero", OpGreaterOrEqual, 0.0, 0.0, true},
		{"less_or_equal less", OpLessOrEqual, 1.0, 2.0, true},
		{"less_or_equal equal", OpLessOrEqual, 1.0, 1.0, true},
		{"less_or_equal greater", OpLessOrEqual, 2.0, 1.0, false},
		{"less_or_equal negative", OpLessOrEqual, -1.0, -1.0, true},
		{"is_empty empty", OpIsEmpty, "", nil, true},
		{"is_empty not empty", OpIsEmpty, "a", nil, false},
		{"is_empty space", OpIsEmpty, " ", nil, false},
		{"is_empty ignores a right", OpIsEmpty, "", "whatever", true},
		{"is_empty ignores a right of another type", OpIsEmpty, "a", 3.0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			params := cmpParams(c.op, c.left, c.right)
			if c.right == nil {
				delete(params, "right")
			}
			got, err := run(t, params)
			if err != nil || got != c.want {
				t.Fatalf("%s(%#v, %#v) = %v, %v; want %v, nil", c.op, c.left, c.right, got, err, c.want)
			}
		})
	}
}

func TestExecuteRefusesTypesTheOperatorDoesNotAccept(t *testing.T) {
	cases := []struct {
		name        string
		op          string
		left, right any
		want        string
	}{
		{"equals number and string", OpEquals, 1.0, "1", "equals needs two values of the same type, got number and string"},
		{"equals string and number", OpEquals, "1", 1.0, "equals needs two values of the same type, got string and number"},
		{"equals bool and string", OpEquals, true, "true", "got boolean and string"},
		{"not_equals bool and number", OpNotEquals, true, 1.0, "not_equals needs two values of the same type, got boolean and number"},
		{"contains number and string", OpContains, 1.0, "a", "contains needs strings, got number and string"},
		{"contains string and bool", OpContains, "a", true, "contains needs strings, got string and boolean"},
		{"starts_with number", OpStartsWith, 1.0, 1.0, "starts_with needs strings, got number and number"},
		{"ends_with bool", OpEndsWith, "a", false, "ends_with needs strings, got string and boolean"},
		{"greater_than strings", OpGreaterThan, "2", "1", "greater_than needs numbers, got string and string"},
		{"less_than number and string", OpLessThan, 1.0, "2", "less_than needs numbers, got number and string"},
		{"greater_or_equal bools", OpGreaterOrEqual, true, false, "greater_or_equal needs numbers, got boolean and boolean"},
		{"less_or_equal string and number", OpLessOrEqual, "1", 2.0, "less_or_equal needs numbers, got string and number"},
		{"is_empty number", OpIsEmpty, 0.0, nil, "is_empty needs a string, got number"},
		{"is_empty bool", OpIsEmpty, false, nil, "is_empty needs a string, got boolean"},
		{"int operand", OpEquals, 1, 1, "int"},
		{"int operand in an order comparison", OpLessThan, 1.0, 2, "int"},
		{"unknown operator", "matches", "a", "a", `"matches"`},
		{"empty operator", "", "a", "a", "operator"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			params := cmpParams(c.op, c.left, c.right)
			if c.right == nil {
				delete(params, "right")
			}
			got, err := run(t, params)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, %v; want an error containing %q", got, err, c.want)
			}
		})
	}
}

func TestExecuteFailsWhenAnOperandIsAbsent(t *testing.T) {
	cases := map[string]struct {
		params node.Values
		want   string
	}{
		"equals without left":            {node.Values{"operator": OpEquals, "right": "a"}, "left"},
		"equals with nil left":           {node.Values{"left": nil, "operator": OpEquals, "right": "a"}, "left"},
		"equals without right":           {node.Values{"left": "a", "operator": OpEquals}, "right"},
		"equals with nil right":          {node.Values{"left": "a", "operator": OpEquals, "right": nil}, "right"},
		"not_equals without right":       {node.Values{"left": "a", "operator": OpNotEquals}, "right"},
		"contains without right":         {node.Values{"left": "a", "operator": OpContains}, "right"},
		"contains with nil left":         {node.Values{"left": nil, "operator": OpContains, "right": "a"}, "left"},
		"starts_with without right":      {node.Values{"left": "a", "operator": OpStartsWith}, "right"},
		"starts_with with nil right":     {node.Values{"left": "a", "operator": OpStartsWith, "right": nil}, "right"},
		"ends_with without left":         {node.Values{"operator": OpEndsWith, "right": "a"}, "left"},
		"ends_with with nil right":       {node.Values{"left": "a", "operator": OpEndsWith, "right": nil}, "right"},
		"greater_than without right":     {node.Values{"left": 1.0, "operator": OpGreaterThan}, "right"},
		"greater_than with nil left":     {node.Values{"left": nil, "operator": OpGreaterThan, "right": 1.0}, "left"},
		"less_than without left":         {node.Values{"operator": OpLessThan, "right": 1.0}, "left"},
		"less_than with nil right":       {node.Values{"left": 1.0, "operator": OpLessThan, "right": nil}, "right"},
		"greater_or_equal without right": {node.Values{"left": 1.0, "operator": OpGreaterOrEqual}, "right"},
		"greater_or_equal with nil left": {node.Values{"left": nil, "operator": OpGreaterOrEqual, "right": 1.0}, "left"},
		"less_or_equal without right":    {node.Values{"left": 1.0, "operator": OpLessOrEqual}, "right"},
		"less_or_equal with nil right":   {node.Values{"left": 1.0, "operator": OpLessOrEqual, "right": nil}, "right"},
		"is_empty without left":          {node.Values{"operator": OpIsEmpty}, "left"},
		"is_empty with nil left":         {node.Values{"left": nil, "operator": OpIsEmpty}, "left"},
		"no operator":                    {node.Values{"left": "a", "right": "a"}, "operator"},
		"nil operator":                   {node.Values{"left": "a", "operator": nil, "right": "a"}, "operator"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := run(t, c.params)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, %v; want an error naming %q", got, err, c.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	operators := []string{OpEquals, OpNotEquals, OpContains, OpStartsWith, OpEndsWith,
		OpGreaterThan, OpLessThan, OpGreaterOrEqual, OpLessOrEqual, OpIsEmpty}
	// The names are written out: they are the contract of the ADR, not the constants.
	wantNames := []string{"equals", "not_equals", "contains", "starts_with", "ends_with",
		"greater_than", "less_than", "greater_or_equal", "less_or_equal", "is_empty"}
	if !slices.Equal(operators, wantNames) {
		t.Fatalf("operators = %v, want %v", operators, wantNames)
	}

	for _, op := range operators {
		t.Run(op, func(t *testing.T) {
			if errs := (Condition{}).Validate(node.Values{"left": "a", "operator": op, "right": "b"}); len(errs) != 0 {
				t.Errorf("a complete condition is refused: %v", errs)
			}
			// a reference is accepted: types are checked when the run starts
			if errs := (Condition{}).Validate(node.Values{"left": "{{ trigger.n }}", "operator": op, "right": "{{ trigger.m }}"}); len(errs) != 0 {
				t.Errorf("references are refused: %v", errs)
			}
			errs := (Condition{}).Validate(node.Values{"left": "a", "operator": op})
			if op == OpIsEmpty {
				if len(errs) != 0 {
					t.Errorf("is_empty without right is refused: %v", errs)
				}
				return
			}
			if len(errs) != 1 || errs[0].Param != "right" {
				t.Errorf("without right = %v, want one error on right", errs)
			}
			for _, empty := range []any{nil, ""} {
				errs := (Condition{}).Validate(node.Values{"left": "a", "operator": op, "right": empty})
				if len(errs) != 1 || errs[0].Param != "right" {
					t.Errorf("right %#v = %v, want one error on right", empty, errs)
				}
			}
		})
	}

	t.Run("is_empty ignores a given right", func(t *testing.T) {
		if errs := (Condition{}).Validate(node.Values{"left": "a", "operator": OpIsEmpty, "right": "x"}); len(errs) != 0 {
			t.Errorf("refused: %v", errs)
		}
	})
	t.Run("a falsy right is a value", func(t *testing.T) {
		for _, right := range []any{0.0, false} {
			if errs := (Condition{}).Validate(node.Values{"left": 1.0, "operator": OpEquals, "right": right}); len(errs) != 0 {
				t.Errorf("right %#v refused: %v", right, errs)
			}
		}
	})
	t.Run("unknown operator", func(t *testing.T) {
		errs := (Condition{}).Validate(node.Values{"left": "a", "operator": "matches", "right": "b"})
		if len(errs) != 1 || errs[0].Param != "operator" {
			t.Fatalf("errs = %v, want one error on operator", errs)
		}
		for _, name := range wantNames {
			if !strings.Contains(errs[0].Message, name) {
				t.Errorf("message %q does not list %q", errs[0].Message, name)
			}
		}
	})
	t.Run("a reference as operator", func(t *testing.T) {
		errs := (Condition{}).Validate(node.Values{"left": "a", "operator": "{{ trigger.op }}", "right": "b"})
		if len(errs) != 1 || errs[0].Param != "operator" {
			t.Fatalf("errs = %v, want one error on operator", errs)
		}
	})
	t.Run("missing operator", func(t *testing.T) {
		errs := (Condition{}).Validate(node.Values{"left": "a", "right": "b"})
		if len(errs) != 1 || errs[0].Param != "operator" {
			t.Fatalf("errs = %v, want one error on operator", errs)
		}
	})
	t.Run("undeclared parameter", func(t *testing.T) {
		errs := (Condition{}).Validate(node.Values{"left": "a", "operator": OpEquals, "right": "b", "extra": "x"})
		if len(errs) != 1 || errs[0].Param != "extra" {
			t.Fatalf("errs = %v, want one error on extra", errs)
		}
	})
	t.Run("missing left", func(t *testing.T) {
		errs := (Condition{}).Validate(node.Values{"operator": OpEquals, "right": "b"})
		if len(errs) != 1 || errs[0].Param != "left" {
			t.Fatalf("errs = %v, want one error on left", errs)
		}
	})
}

func TestDefinition(t *testing.T) {
	d := Condition{}.Definition()
	if d.Type != "core.condition" || d.Kind != node.KindCondition || d.Service() != "core" {
		t.Errorf("definition = %+v", d)
	}
	if !slices.Equal(d.Keys, []string{node.ResultKey}) {
		t.Errorf("keys = %v", d.Keys)
	}
	want := map[string]node.Param{
		"left":     {Name: "left", Type: node.TypeAny, Required: true},
		"operator": {Name: "operator", Type: node.TypeString, Required: true, Options: operators},
		"right":    {Name: "right", Type: node.TypeAny},
	}
	if len(d.Params) != len(want) {
		t.Fatalf("params = %+v", d.Params)
	}
	for _, p := range d.Params {
		w := want[p.Name]
		if p.Type != w.Type || p.Required != w.Required || !slices.Equal(p.Options, w.Options) {
			t.Errorf("param %s = %+v, want type %s required %v options %v", p.Name, p, w.Type, w.Required, w.Options)
		}
	}
	if Service.ID != "core" || Service.Auth != node.AuthNone || Service.Name == "" || Service.Description == "" {
		t.Errorf("service = %+v", Service)
	}
}

func TestConformance(t *testing.T) { nodetest.Conformance(t, Condition{}) }
