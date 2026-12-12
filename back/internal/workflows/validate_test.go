package workflows_test

import (
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

func send(id string) workflows.Step {
	return workflows.Step{ID: id, Type: "fake.send", Params: map[string]any{"to": "a@b.c"}}
}

func typed(id, typ string) workflows.Step { return workflows.Step{ID: id, Type: typ} }

// full is the MVP shape: a trigger, two reactions, a condition with a
// reaction in each branch.
func full() workflows.Definition {
	return workflows.Definition{
		Trigger:   typed("trigger", "fake.opened"),
		Reactions: []workflows.Step{send("node_1"), send("node_2")},
		Condition: &workflows.Condition{
			Step: typed("node_3", "fake.equals"),
			Then: []workflows.Step{send("node_4")},
			Else: []workflows.Step{send("node_5")},
		},
	}
}

func TestValidateAcceptsEveryValidShape(t *testing.T) {
	r := nodetest.Registry(t)
	cases := map[string]func(*workflows.Definition){
		"trigger, reactions and a condition":  func(*workflows.Definition) {},
		"a single reaction, no condition":     func(d *workflows.Definition) { d.Reactions, d.Condition = d.Reactions[:1], nil },
		"a condition right after the trigger": func(d *workflows.Definition) { d.Reactions = nil },
		"an empty then branch":                func(d *workflows.Definition) { d.Condition.Then = nil },
		"an empty else branch":                func(d *workflows.Definition) { d.Condition.Else = nil },
		"only an else branch, no chain":       func(d *workflows.Definition) { d.Reactions, d.Condition.Then = nil, nil },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			d := full()
			change(&d)
			if got := workflows.Validate(d, r); got != nil {
				t.Fatalf("Validate() = %+v, want no problem", got)
			}
		})
	}
}

func TestValidateRefusesEachBrokenRule(t *testing.T) {
	r := nodetest.Registry(t)
	cases := map[string]struct {
		change func(*workflows.Definition)
		want   workflows.Problem // Message is a part of the expected message
	}{
		"only a trigger": {
			func(d *workflows.Definition) { d.Reactions, d.Condition = nil, nil },
			workflows.Problem{Message: "at least one reaction"},
		},
		"a condition with both branches empty": {
			func(d *workflows.Definition) { d.Condition.Then, d.Condition.Else = nil, nil },
			workflows.Problem{Step: "node_3", Message: "at least one of its branches"},
		},
		"a reaction as the trigger": {
			func(d *workflows.Definition) { d.Trigger = send("trigger") },
			workflows.Problem{Step: "trigger", Message: "is of kind reaction, this place needs kind action"},
		},
		"a trigger in the chain": {
			func(d *workflows.Definition) { d.Reactions[1] = typed("node_2", "fake.opened") },
			workflows.Problem{Step: "node_2", Message: "is of kind action, this place needs kind reaction"},
		},
		"a second condition in the chain": {
			func(d *workflows.Definition) { d.Reactions[0] = typed("node_1", "fake.equals") },
			workflows.Problem{Step: "node_1", Message: "is of kind condition, this place needs kind reaction"},
		},
		"a condition nested in a branch": {
			func(d *workflows.Definition) { d.Condition.Else[0] = typed("node_5", "fake.equals") },
			workflows.Problem{Step: "node_5", Message: "is of kind condition, this place needs kind reaction"},
		},
		"a reaction in the place of the condition": {
			func(d *workflows.Definition) { d.Condition.Step = send("node_3") },
			workflows.Problem{Step: "node_3", Message: "is of kind reaction, this place needs kind condition"},
		},
		"a type no node registered": {
			func(d *workflows.Definition) { d.Reactions[0].Type = "fake.removed" },
			workflows.Problem{Step: "node_1", Message: `unknown node type: "fake.removed"`},
		},
		"a required parameter missing": {
			func(d *workflows.Definition) { d.Condition.Then[0].Params = nil },
			workflows.Problem{Step: "node_4", Param: "to", Message: "is required"},
		},
		"an undeclared parameter": {
			func(d *workflows.Definition) { d.Reactions[1].Params["cc"] = "x" },
			workflows.Problem{Step: "node_2", Param: "cc", Message: "is not a parameter"},
		},
		"two steps with the same id, across branches": {
			func(d *workflows.Definition) { d.Condition.Else[0].ID = "node_4" },
			workflows.Problem{Step: "node_4", Message: "two steps have this id"},
		},
		"a NUL character in a parameter": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "a\u0000b" },
			workflows.Problem{Step: "node_1", Param: "to", Message: "U+0000"},
		},
		"a step without id": {
			func(d *workflows.Definition) { d.Reactions[0].ID = "" },
			workflows.Problem{Message: "a step id is lowercase"},
		},
		"a step id with a dot": {
			func(d *workflows.Definition) { d.Reactions[0].ID = "node.1" },
			workflows.Problem{Step: "node.1", Message: "a step id is lowercase"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d := full()
			c.change(&d)
			got := workflows.Validate(d, r)
			if len(got) != 1 || got[0].Step != c.want.Step || got[0].Param != c.want.Param ||
				!strings.Contains(got[0].Message, c.want.Message) {
				t.Fatalf("Validate() = %+v, want one problem like %+v", got, c.want)
			}
		})
	}
}

func TestValidateReferences(t *testing.T) {
	r := nodetest.Registry(t)
	accepted := map[string]func(*workflows.Definition){
		"a key of the trigger":         func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{ trigger.author }}" },
		"a key of an earlier reaction": func(d *workflows.Definition) { d.Reactions[1].Params["to"] = "{{ node_1.id }}" },
		"no spaces, inside a sentence": func(d *workflows.Definition) {
			d.Reactions[0].Params["to"] = "PR by {{trigger.author}} on {{ trigger.subject }}"
		},
		"the condition reads the chain":      func(d *workflows.Definition) { d.Condition.Params = map[string]any{"left": "{{ node_2.id }}"} },
		"a branch reads the condition":       func(d *workflows.Definition) { d.Condition.Then[0].Params["to"] = "{{ node_3.result }}" },
		"a branch reads an earlier reaction": func(d *workflows.Definition) { d.Condition.Else[0].Params["to"] = "{{ node_2.id }}" },
		"text that only looks like one":      func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{ trigger.nope } and {{ unclosed" },
	}
	for name, change := range accepted {
		t.Run(name, func(t *testing.T) {
			d := full()
			change(&d)
			if got := workflows.Validate(d, r); got != nil {
				t.Fatalf("Validate() = %+v, want no problem", got)
			}
		})
	}

	refused := map[string]struct {
		change func(*workflows.Definition)
		want   workflows.Problem // Message is a part of the expected message
	}{
		"an undeclared key": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{ trigger.body }}" },
			workflows.Problem{Step: "node_1", Param: "to", Message: `step "trigger" publishes no key "body"`},
		},
		"a list where the node wants a string": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = []any{"{{ trigger.author }}"} },
			workflows.Problem{Step: "node_1", Param: "to", Message: "must be a string"},
		},
		"a later step": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{ node_2.id }}" },
			workflows.Problem{Step: "node_1", Param: "to", Message: `no step named "node_2" comes before`},
		},
		"a step of the other branch": {
			func(d *workflows.Definition) { d.Condition.Else[0].Params["to"] = "{{ node_4.id }}" },
			workflows.Problem{Step: "node_5", Param: "to", Message: `no step named "node_4" comes before`},
		},
		"a step that does not exist": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{ nope.id }}" },
			workflows.Problem{Step: "node_1", Param: "to", Message: `no step named "nope"`},
		},
		"the condition reads itself": {
			func(d *workflows.Definition) { d.Condition.Params = map[string]any{"left": "{{ node_3.result }}"} },
			workflows.Problem{Step: "node_3", Param: "left", Message: `no step named "node_3" comes before`},
		},
		"a reference without key": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{ trigger. }}" },
			workflows.Problem{Step: "node_1", Param: "to", Message: "{{ trigger. }} is not {{ <step id>.<key> }}"},
		},
		"a reference without dot": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{ trigger }}" },
			workflows.Problem{Step: "node_1", Param: "to", Message: "is not {{ <step id>.<key> }}"},
		},
		"a path deeper than a key": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{ trigger.author.login }}" },
			workflows.Problem{Step: "node_1", Param: "to", Message: "is not {{ <step id>.<key> }}"},
		},
		"an empty reference": {
			func(d *workflows.Definition) { d.Reactions[0].Params["to"] = "{{}}" },
			workflows.Problem{Step: "node_1", Param: "to", Message: "{{}} is not"},
		},
		"a step of unknown type is reported once": {
			func(d *workflows.Definition) {
				d.Reactions[0].Type = "fake.removed"
				d.Reactions[1].Params["to"] = "{{ node_1.anything }}"
			},
			workflows.Problem{Step: "node_1", Message: "unknown node type"},
		},
	}
	for name, c := range refused {
		t.Run(name, func(t *testing.T) {
			d := full()
			c.change(&d)
			got := workflows.Validate(d, r)
			if len(got) != 1 || got[0].Step != c.want.Step || got[0].Param != c.want.Param ||
				!strings.Contains(got[0].Message, c.want.Message) {
				t.Fatalf("Validate() = %+v, want one problem like %+v", got, c.want)
			}
		})
	}
}

// A list or an object is refused by its type, and Validate still reports what
// is wrong inside it, so a client sees every problem at once.
func TestValidateLooksInsideAListItRefuses(t *testing.T) {
	r := nodetest.Registry(t)
	for name, c := range map[string]struct {
		value any
		want  string // a part of the second message
	}{
		"a NUL character":   {[]any{map[string]any{"k": "\u0000"}}, "U+0000"},
		"an undeclared key": {[]any{map[string]any{"k": "{{ trigger.body }}"}}, `publishes no key "body"`},
	} {
		t.Run(name, func(t *testing.T) {
			d := full()
			d.Reactions[0].Params["to"] = c.value
			got := workflows.Validate(d, r)
			var messages []string
			for _, p := range got {
				if p.Step != "node_1" || p.Param != "to" {
					t.Errorf("problem %+v, want it on node_1.to", p)
				}
				messages = append(messages, p.Message)
			}
			all := strings.Join(messages, " | ")
			if len(got) != 2 || !strings.Contains(all, "must be a string") || !strings.Contains(all, c.want) {
				t.Fatalf("Validate() = %+v, want the type and %q", got, c.want)
			}
		})
	}
}

func TestValidateNameIsOneToOneHundredCharacters(t *testing.T) {
	cases := map[string]struct {
		name string
		ok   bool
	}{
		"empty":                   {"", false},
		"one character":           {"a", true},
		"100 two-byte characters": {strings.Repeat("é", 100), true},
		"101 characters":          {strings.Repeat("a", 101), false},
		"the character U+0000":    {"a\x00b", false},
	}
	for label, c := range cases {
		problems := workflows.ValidateName(c.name)
		if (len(problems) == 0) != c.ok || (!c.ok && problems[0].Param != "name") {
			t.Errorf("%s: ValidateName() = %+v, want accepted = %v", label, problems, c.ok)
		}
	}
}

func TestValidateReportsTheFirstHundredProblems(t *testing.T) {
	r := nodetest.Registry(t)
	for broken, want := range map[int]int{0: 0, 1: 1, 99: 99, 100: 100, 101: 100, 4000: 100} {
		d := full()
		d.Reactions[0].Params["to"] = "x" + strings.Repeat("{{}}", broken)
		if got := len(workflows.Validate(d, r)); got != want {
			t.Errorf("%d broken references: %d problems, want %d", broken, got, want)
		}
	}
}

func TestValidateRepeatsAtMost64CharactersOfAName(t *testing.T) {
	r := nodetest.Registry(t)
	for name, want := range map[string]string{
		strings.Repeat("é", 64): strings.Repeat("é", 64),
		strings.Repeat("é", 65): strings.Repeat("é", 64) + "…",
	} {
		d := full()
		d.Reactions[0].ID = name // breaks the rule on ids
		if got := workflows.Validate(d, r); len(got) != 1 || got[0].Step != want {
			t.Errorf("step id of %d bytes: Validate() = %+v, want one problem of step %s", len(name), got, want)
		}
		d = full()
		d.Reactions[0].Params[name] = "x" // not a parameter of the node
		if got := workflows.Validate(d, r); len(got) != 1 || got[0].Param != want {
			t.Errorf("parameter of %d bytes: Validate() = %+v, want one problem of parameter %s", len(name), got, want)
		}
	}
}
