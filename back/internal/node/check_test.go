package node_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

func TestCheckAcceptsAValidDefinitionOfEachKind(t *testing.T) {
	trigger := nodetest.Reaction("opened").Def
	trigger.Kind, trigger.Detection = node.KindAction, node.DetectionWebhook
	condition := nodetest.Reaction("matches").Def
	condition.Kind, condition.Keys = node.KindCondition, []string{node.ResultKey}

	for _, d := range []node.Definition{trigger, nodetest.Reaction("send").Def, condition} {
		if err := node.Check(d); err != nil {
			t.Errorf("%s: %v", d.Kind, err)
		}
	}
}

func TestCheckRefusesEachBrokenRule(t *testing.T) {
	cases := map[string]struct {
		change func(*node.Definition)
		want   string
	}{
		"type without service":      {func(d *node.Definition) { d.Type = "send" }, "is not <service>.<name>"},
		"type in capitals":          {func(d *node.Definition) { d.Type = "fake.Send" }, "is not <service>.<name>"},
		"unknown kind":              {func(d *node.Definition) { d.Kind = "loop" }, "is not action, reaction or condition"},
		"trigger without detection": {func(d *node.Definition) { d.Kind = node.KindAction }, "a trigger detects by"},
		"reaction with detection":   {func(d *node.Definition) { d.Detection = node.DetectionPolling }, "only a trigger has a detection"},
		"condition without result":  {func(d *node.Definition) { d.Kind = node.KindCondition }, "a condition publishes the key"},
		"no description":            {func(d *node.Definition) { d.Description = "" }, "name and description are required"},
		"parameter twice":           {func(d *node.Definition) { d.Params = append(d.Params, d.Params[0]) }, `parameter "to" is declared twice`},
		"parameter of unknown type": {func(d *node.Definition) { d.Params[0].Type = "date" }, `unknown type "date"`},
		"key with a dot":            {func(d *node.Definition) { d.Keys = []string{"a.b"} }, `key "a.b" is not`},
		"key twice":                 {func(d *node.Definition) { d.Keys = []string{"id", "id"} }, `key "id" is declared twice`},
		"options on a number": {func(d *node.Definition) {
			d.Params[0].Type, d.Params[0].Options = node.TypeNumber, []string{"1"}
		}, `parameter "to" lists options but is of type "number"`},
		"picker on a number": {func(d *node.Definition) {
			d.Params[0].Type, d.Params[0].Picker = node.TypeNumber, "github.repositories"
		}, `parameter "to" has the picker "github.repositories" but is of type "number"`},
		"options empty": {func(d *node.Definition) { d.Params[0].Options = []string{} }, `parameter "to" lists no option`},
		"empty option":  {func(d *node.Definition) { d.Params[0].Options = []string{"a", ""} }, `parameter "to": option "" is empty`},
		"option twice":  {func(d *node.Definition) { d.Params[0].Options = []string{"a", "a"} }, `parameter "to": option "a" is declared twice`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d := nodetest.Reaction("send").Def
			c.change(&d)
			err := node.Check(d)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Check() = %v, want an error containing %q", err, c.want)
			}
		})
	}
}

func TestCheckParams(t *testing.T) {
	d := nodetest.Reaction("send").Def
	d.Params = append(d.Params, node.Param{Name: "subject", Type: node.TypeString})

	cases := map[string]struct {
		params node.Values
		want   []string // refused parameters, sorted
	}{
		"nothing given":         {node.Values{}, []string{"to"}},
		"required empty":        {node.Values{"to": ""}, []string{"to"}},
		"required null":         {node.Values{"to": nil}, []string{"to"}},
		"required given":        {node.Values{"to": "a@b.c"}, nil},
		"optional left out":     {node.Values{"to": "{{ trigger.author }}"}, nil},
		"undeclared parameters": {node.Values{"to": "x", "zz": 1.0, "bcc": "y"}, []string{"bcc", "zz"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, e := range node.CheckParams(d, c.params) {
				got = append(got, e.Param)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("refused %v, want %v", got, c.want)
			}
		})
	}
}

func TestCheckParamsTypes(t *testing.T) {
	values := map[string]any{"string": "x", "reference": "{{ trigger.author }}", "number": 2.0, "zero": 0.0, "boolean": true, "false": false, "list": []any{"a"}, "object": map[string]any{"a": 1.0}}
	accepted := map[node.ParamType][]string{
		node.TypeString:  {"string", "reference"},
		node.TypeNumber:  {"string", "reference", "number", "zero"},
		node.TypeBoolean: {"string", "reference", "boolean", "false"},
		node.TypeAny:     {"string", "reference", "number", "zero", "boolean", "false"},
	}
	for typ, fits := range accepted {
		for name, v := range values {
			t.Run(string(typ)+"/"+name, func(t *testing.T) {
				d := nodetest.Reaction("send").Def
				d.Params = []node.Param{{Name: "p", Type: typ}}
				errs := node.CheckParams(d, node.Values{"p": v})
				if want := !slices.Contains(fits, name); (len(errs) > 0) != want {
					t.Fatalf("CheckParams(%s = %#v) = %v, refused should be %v", typ, v, errs, want)
				}
				if len(errs) > 0 && (errs[0].Param != "p" || errs[0].Message == "") {
					t.Errorf("error %+v, want one on p with a message", errs[0])
				}
			})
		}
	}
}

// A picker only helps to fill the field: the values CheckParams accepts are
// the same with or without it.
func TestCheckAcceptsAPickerOnAStringAndStaysFreeText(t *testing.T) {
	d := nodetest.Reaction("send").Def
	d.Params[0].Picker = "github.repositories"
	if err := node.Check(d); err != nil {
		t.Fatalf("Check() = %v, want nil", err)
	}
	if errs := node.CheckParams(d, node.Values{"to": "a value the list does not hold"}); len(errs) != 0 {
		t.Errorf("CheckParams() = %v, want nil: a picker offers a value, it does not restrict one", errs)
	}
}

func TestCheckAcceptsAParameterWithOptions(t *testing.T) {
	d := nodetest.Reaction("send").Def
	d.Params[0].Options = []string{"a"}
	if err := node.Check(d); err != nil {
		t.Errorf("Check() = %v, want nil", err)
	}
}

// A parameter with options takes one of them as written: another string, a
// reference or a value of another type is refused, and the message lists them.
func TestCheckParamsAcceptsOnlyTheOptionsOfAParameter(t *testing.T) {
	d := nodetest.Reaction("send").Def
	d.Params = []node.Param{{Name: "op", Type: node.TypeString, Options: []string{"equals", "contains"}}}
	cases := map[string]struct {
		value   any
		refused bool
	}{
		"first option":    {"equals", false},
		"last option":     {"contains", false},
		"another string":  {"equal", true},
		"other case":      {"Equals", true},
		"a reference":     {"{{ trigger.op }}", true},
		"a number":        {1.0, true},
		"left out (null)": {nil, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			errs := node.CheckParams(d, node.Values{"op": c.value})
			if (len(errs) > 0) != c.refused {
				t.Fatalf("CheckParams(op = %#v) = %v, refused should be %v", c.value, errs, c.refused)
			}
			if !c.refused {
				return
			}
			if errs[0].Param != "op" {
				t.Errorf("error %+v, want one on op", errs[0])
			}
			// A value of another type is told the type it needs; a string, the
			// options it may take.
			if _, ok := c.value.(string); ok && !strings.Contains(errs[0].Message, "equals, contains") {
				t.Errorf("message %q does not list the options", errs[0].Message)
			}
		})
	}
}

func TestCheckParamsAcceptsAnOptionalParameterLeftOutOrNull(t *testing.T) {
	d := nodetest.Reaction("send").Def
	d.Params = []node.Param{{Name: "p", Type: node.TypeNumber}}
	for name, params := range map[string]node.Values{"left out": {}, "null": {"p": nil}} {
		if errs := node.CheckParams(d, params); errs != nil {
			t.Errorf("%s: CheckParams = %v, want nil", name, errs)
		}
	}
}

func TestCheckParamsSaysWhichTypeItWants(t *testing.T) {
	d := nodetest.Reaction("send").Def
	d.Params = []node.Param{{Name: "n", Type: node.TypeNumber}, {Name: "a", Type: node.TypeAny}}
	got := node.CheckParams(d, node.Values{"n": true, "a": []any{}})
	want := []node.FieldError{
		{Param: "a", Message: "must be a string, a number or a boolean"},
		{Param: "n", Message: "is a boolean, must be a number"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("CheckParams = %+v, want %+v", got, want)
	}
}

func TestFakeReactionKeepsTheContract(t *testing.T) {
	nodetest.Conformance(t, nodetest.Reaction("send"))
}

func TestCheckAcceptsEachParameterType(t *testing.T) {
	// "any" is written as a literal so the test fails on the old code by its
	// behavior (the type is refused), not by a compile error.
	for _, typ := range []node.ParamType{"string", "number", "boolean", "any"} {
		t.Run(string(typ), func(t *testing.T) {
			d := nodetest.Reaction("send").Def
			d.Params[0].Type = typ
			if err := node.Check(d); err != nil {
				t.Fatalf("Check() = %v, want nil", err)
			}
		})
	}
}

func TestMissing(t *testing.T) {
	params := node.Values{"empty": "", "null": nil, "zero": 0.0, "false": false, "text": "x"}
	for name, want := range map[string]bool{
		"absent": true, "empty": true, "null": true, "zero": false, "false": false, "text": false,
	} {
		if got := node.Missing(params, name); got != want {
			t.Errorf("Missing(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestTypeOf(t *testing.T) {
	cases := map[string]struct {
		v    any
		want node.ParamType
		ok   bool
	}{
		"string":  {"a", node.TypeString, true},
		"empty":   {"", node.TypeString, true},
		"number":  {0.0, node.TypeNumber, true},
		"boolean": {false, node.TypeBoolean, true},
		"int":     {1, "", false},
		"nil":     {nil, "", false},
		"list":    {[]any{}, "", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := node.TypeOf(c.v)
			if got != c.want || ok != c.ok {
				t.Fatalf("TypeOf(%v) = %q, %v; want %q, %v", c.v, got, ok, c.want, c.ok)
			}
		})
	}
}
