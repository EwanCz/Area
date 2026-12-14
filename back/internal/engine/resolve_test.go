package engine

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/workflows"
)

func typedReaction(name string, params ...node.Param) *spy {
	d := def("fake."+name, node.KindReaction)
	d.Params = params
	return &spy{def: d, out: node.Values{"id": "step-out"}}
}

func TestResolveSubstitutesPublishedValues(t *testing.T) {
	first := typedReaction("first",
		node.Param{Name: "title", Type: node.TypeString},
		node.Param{Name: "summary", Type: node.TypeString},
		node.Param{Name: "plain", Type: node.TypeString},
	)
	first.out = node.Values{"id": "msg-99"}
	cond := condition(true)
	cond.def.Params = []node.Param{
		{Name: "left", Type: node.TypeAny},
		{Name: "right", Type: node.TypeAny},
	}
	second := typedReaction("second",
		node.Param{Name: "from_prev", Type: node.TypeString},
		node.Param{Name: "from_cond", Type: node.TypeString},
		node.Param{Name: "raw_cond", Type: node.TypeAny},
	)

	e := &Engine{Registry: registry(t, trigger(), first, cond, second)}
	res := e.Run(t.Context(), bob, workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Reactions: []workflows.Step{{
			ID:   "n1",
			Type: "fake.first",
			Params: map[string]any{
				"title":   "{{ trigger.title }}",
				"summary": "PR #{{trigger.number}} by {{ trigger.author }}: {{ trigger.title }}",
				"plain":   "{ trigger.nope } and {{ unclosed",
			},
		}},
		Condition: &workflows.Condition{
			Step: workflows.Step{
				ID:   "cond",
				Type: "fake.cond",
				Params: map[string]any{
					"left":  "{{ trigger.number }}",
					"right": 42.0,
				},
			},
			Then: []workflows.Step{{
				ID:   "n2",
				Type: "fake.second",
				Params: map[string]any{
					"from_prev": "sent {{ n1.id }} for {{ n1.id }}",
					"from_cond": "{{ cond.result }}",
					"raw_cond":  "{{ cond.result }}",
				},
			}},
		},
	}, node.Values{
		"title":  "Fix crash",
		"author": "alice",
		"number": 42.0,
	})

	if res.Status != StatusSucceeded || res.Err != nil {
		t.Fatalf("got status %q err %v, want succeeded", res.Status, res.Err)
	}
	if first.params["title"] != "Fix crash" {
		t.Errorf("n1 title = %#v, want %q", first.params["title"], "Fix crash")
	}
	if first.params["summary"] != "PR #42 by alice: Fix crash" {
		t.Errorf("n1 summary = %#v, want %q", first.params["summary"], "PR #42 by alice: Fix crash")
	}
	if first.params["plain"] != "{ trigger.nope } and {{ unclosed" {
		t.Errorf("n1 plain = %#v, want plain text untouched", first.params["plain"])
	}
	if cond.params["left"] != 42.0 {
		t.Errorf("cond left = %#v (%T), want 42.0 (float64)", cond.params["left"], cond.params["left"])
	}
	if second.params["from_prev"] != "sent msg-99 for msg-99" {
		t.Errorf("n2 from_prev = %#v, want %q", second.params["from_prev"], "sent msg-99 for msg-99")
	}
	if second.params["from_cond"] != "true" {
		t.Errorf("n2 from_cond = %#v (%T), want %q", second.params["from_cond"], second.params["from_cond"], "true")
	}
	if second.params["raw_cond"] != true {
		t.Errorf("n2 raw_cond = %#v (%T), want true (bool)", second.params["raw_cond"], second.params["raw_cond"])
	}
	// StepResult.Params records the resolved values the node received.
	if res.Steps[1].Params["summary"] != "PR #42 by alice: Fix crash" {
		t.Errorf("step result params = %#v, want resolved summary", res.Steps[1].Params)
	}
}

func TestResolvePreservesTypesAndFormatsTextParams(t *testing.T) {
	a := typedReaction("a",
		node.Param{Name: "as_text_num", Type: node.TypeString},
		node.Param{Name: "as_text_big", Type: node.TypeString},
		node.Param{Name: "as_text_frac", Type: node.TypeString},
		node.Param{Name: "as_text_bool", Type: node.TypeString},
		node.Param{Name: "as_text_list", Type: node.TypeString},
		node.Param{Name: "as_text_obj", Type: node.TypeString},
		node.Param{Name: "embedded", Type: node.TypeString},
		node.Param{Name: "num_param", Type: node.TypeNumber},
		node.Param{Name: "any_zero", Type: node.TypeAny},
		node.Param{Name: "any_false", Type: node.TypeAny},
		node.Param{Name: "any_empty", Type: node.TypeAny},
	)
	e := &Engine{Registry: registry(t, trigger(), a)}
	res := e.Run(t.Context(), bob, workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Reactions: []workflows.Step{{
			ID:   "n1",
			Type: "fake.a",
			Params: map[string]any{
				"as_text_num":  "{{ trigger.num }}",
				"as_text_big":  "{{ trigger.big }}",
				"as_text_frac": "{{ trigger.frac }}",
				"as_text_bool": "{{ trigger.flag }}",
				"as_text_list": "{{ trigger.tags }}",
				"as_text_obj":  "{{ trigger.meta }}",
				"embedded":     "n={{ trigger.num }}, f={{ trigger.flag }}, tags={{ trigger.tags }}",
				"num_param":    "{{ trigger.num }}",
				"any_zero":     "{{ trigger.zero }}",
				"any_false":    "{{ trigger.flag }}",
				"any_empty":    "{{ trigger.empty }}",
			},
		}},
	}, node.Values{
		"num":   42.0,
		"big":   1234567.0,
		"frac":  3.25,
		"flag":  false,
		"zero":  0.0,
		"empty": "",
		"tags":  []any{"a", "b<c"},
		"meta":  map[string]any{"k": 1.0},
	})

	if res.Status != StatusSucceeded || res.Err != nil {
		t.Fatalf("got status %q err %v, want succeeded", res.Status, res.Err)
	}
	want := map[string]any{
		"as_text_num":  "42",
		"as_text_big":  "1234567",
		"as_text_frac": "3.25",
		"as_text_bool": "false",
		"as_text_list": `["a","b<c"]`,
		"as_text_obj":  `{"k":1}`,
		"embedded":     `n=42, f=false, tags=["a","b<c"]`,
		"num_param":    42.0,
		"any_zero":     0.0,
		"any_false":    false,
		"any_empty":    "",
	}
	for k, w := range want {
		if !reflect.DeepEqual(a.params[k], w) {
			t.Errorf("param %q = %#v (%T), want %#v (%T)", k, a.params[k], a.params[k], w, w)
		}
	}
}

func TestResolveNeverRescansOrEvaluatesValues(t *testing.T) {
	a := typedReaction("a",
		node.Param{Name: "standalone_ref", Type: node.TypeString},
		node.Param{Name: "embedded_ref", Type: node.TypeString},
		node.Param{Name: "code", Type: node.TypeString},
	)
	e := &Engine{Registry: registry(t, trigger(), a)}
	res := e.Run(t.Context(), bob, workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Reactions: []workflows.Step{{
			ID:   "n1",
			Type: "fake.a",
			Params: map[string]any{
				"standalone_ref": "{{ trigger.subject }}",
				"embedded_ref":   "Re: {{ trigger.subject }} ({{ trigger.author }})",
				"code":           "Body: {{ trigger.payload }}",
			},
		}},
	}, node.Values{
		"subject": "{{ trigger.secret }}",
		"secret":  "do-not-leak",
		"author":  "alice",
		"payload": "$(rm -rf /); 1 + 1; {{ .Env.SECRET }}",
	})

	if res.Status != StatusSucceeded || res.Err != nil {
		t.Fatalf("got status %q err %v, want succeeded", res.Status, res.Err)
	}
	if a.params["standalone_ref"] != "{{ trigger.secret }}" {
		t.Errorf("standalone_ref = %#v, want literal {{ trigger.secret }}", a.params["standalone_ref"])
	}
	if a.params["embedded_ref"] != "Re: {{ trigger.secret }} (alice)" {
		t.Errorf("embedded_ref = %#v, want literal reference preserved", a.params["embedded_ref"])
	}
	if a.params["code"] != "Body: $(rm -rf /); 1 + 1; {{ .Env.SECRET }}" {
		t.Errorf("code = %#v, want verbatim text", a.params["code"])
	}
}

func TestResolveNestedValuesAndDefensiveCopies(t *testing.T) {
	first := typedReaction("first",
		node.Param{Name: "nested", Type: node.TypeAny},
		node.Param{Name: "shared", Type: node.TypeAny},
	)
	first.onCall = func() {
		// Mutating a received map must not corrupt what the trigger published.
		if m, ok := first.params["shared"].(map[string]any); ok {
			m["k"] = "mutated"
		}
	}
	second := typedReaction("second", node.Param{Name: "shared", Type: node.TypeAny})
	origParams := map[string]any{
		"nested": []any{map[string]any{"msg": "Hi {{ trigger.author }}", "n": "{{ trigger.num }}"}},
		"shared": "{{ trigger.meta }}",
	}
	e := &Engine{Registry: registry(t, trigger(), first, second)}
	res := e.Run(t.Context(), bob, workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Reactions: []workflows.Step{
			{ID: "n1", Type: "fake.first", Params: origParams},
			{ID: "n2", Type: "fake.second", Params: map[string]any{"shared": "{{ trigger.meta }}"}},
		},
	}, node.Values{
		"author": "alice",
		"num":    7.0,
		"meta":   map[string]any{"k": "original"},
	})

	if res.Status != StatusSucceeded || res.Err != nil {
		t.Fatalf("got status %q err %v, want succeeded", res.Status, res.Err)
	}
	wantNested := []any{map[string]any{"msg": "Hi alice", "n": 7.0}}
	if !reflect.DeepEqual(first.params["nested"], wantNested) {
		t.Errorf("nested = %#v, want %#v", first.params["nested"], wantNested)
	}
	// Original workflow definition params must remain untouched.
	if origSlice := origParams["nested"].([]any)[0].(map[string]any); origSlice["msg"] != "Hi {{ trigger.author }}" {
		t.Errorf("definition params mutated: %#v", origParams)
	}
	if second.params["shared"].(map[string]any)["k"] != "original" {
		t.Errorf("second step saw mutated published map: %#v", second.params["shared"])
	}
}

func TestResolveFailsBeforeCallingNodeOnMissingOrInvalidReference(t *testing.T) {
	cases := []struct {
		name      string
		params    map[string]any
		trigger   node.Values
		wantErr   error
		wantInErr []string
	}{
		{
			name:      "key absent from trigger",
			params:    map[string]any{"to": "{{ trigger.missing }}"},
			trigger:   node.Values{"author": "alice"},
			wantErr:   ErrMissingValue,
			wantInErr: []string{"to", "{{ trigger.missing }}"},
		},
		{
			name:      "key embedded in text is absent",
			params:    map[string]any{"subject": "Hi {{ trigger.missing }}!"},
			trigger:   node.Values{"author": "alice"},
			wantErr:   ErrMissingValue,
			wantInErr: []string{"subject", "{{ trigger.missing }}"},
		},
		{
			name:      "key published as nil",
			params:    map[string]any{"to": "{{ trigger.author }}"},
			trigger:   node.Values{"author": nil},
			wantErr:   ErrMissingValue,
			wantInErr: []string{"to", "{{ trigger.author }}"},
		},
		{
			name:      "unknown step",
			params:    map[string]any{"to": "{{ ghost.author }}"},
			trigger:   node.Values{"author": "alice"},
			wantErr:   ErrMissingValue,
			wantInErr: []string{"to", "{{ ghost.author }}"},
		},
		{
			name:      "invalid reference syntax",
			params:    map[string]any{"to": "{{ trigger }}"},
			trigger:   node.Values{"author": "alice"},
			wantErr:   ErrInvalidReference,
			wantInErr: []string{"to", "{{ trigger }}"},
		},
		{
			name:      "empty reference syntax",
			params:    map[string]any{"to": "{{}}"},
			trigger:   node.Values{"author": "alice"},
			wantErr:   ErrInvalidReference,
			wantInErr: []string{"to", "{{}}"},
		},
		{
			name:      "multiline reference with interior newline",
			params:    map[string]any{"subject": "PR {{ trigger.\nnumber }}"},
			trigger:   node.Values{"number": 42.0},
			wantErr:   ErrInvalidReference,
			wantInErr: []string{"subject", "{{ trigger.\nnumber }}"},
		},
		{
			name:      "standalone multiline reference",
			params:    map[string]any{"to": "{{ \ntrigger.author }}"},
			trigger:   node.Values{"author": "alice"},
			wantErr:   ErrInvalidReference,
			wantInErr: []string{"to", "{{ \ntrigger.author }}"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, b := typedReaction("a",
				node.Param{Name: "to", Type: node.TypeString},
				node.Param{Name: "subject", Type: node.TypeString},
			), reaction("b")
			e := &Engine{Registry: registry(t, trigger(), a, b)}
			res := e.Run(context.Background(), bob, workflows.Definition{
				Trigger: step("trigger", "fake.trig"),
				Reactions: []workflows.Step{
					{ID: "n1", Type: "fake.a", Params: tc.params},
					step("n2", "fake.b"),
				},
			}, tc.trigger)

			if res.Status != StatusFailed {
				t.Fatalf("status = %q, want failed", res.Status)
			}
			if !errors.Is(res.Err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", res.Err, tc.wantErr)
			}
			for _, sub := range tc.wantInErr {
				if !strings.Contains(res.Err.Error(), sub) {
					t.Errorf("err %q does not name %q", res.Err.Error(), sub)
				}
			}
			if a.calls != 0 || b.calls != 0 {
				t.Errorf("calls: n1=%d n2=%d, want 0 and 0", a.calls, b.calls)
			}
			if len(res.Steps) != 2 || res.Steps[1].ID != "n1" || !errors.Is(res.Steps[1].Err, tc.wantErr) || res.Steps[1].Keys != nil || res.Steps[1].Params != nil {
				t.Errorf("failing step = %+v, want n1 failed with %v and nil params/keys", res.Steps, tc.wantErr)
			}
		})
	}
}

func TestResolveMissingErrorIsDeterministicAcrossParameters(t *testing.T) {
	a := typedReaction("a",
		node.Param{Name: "alpha", Type: node.TypeString},
		node.Param{Name: "beta", Type: node.TypeString},
		node.Param{Name: "gamma", Type: node.TypeString},
	)
	e := &Engine{Registry: registry(t, trigger(), a)}
	def := workflows.Definition{
		Trigger: step("trigger", "fake.trig"),
		Reactions: []workflows.Step{{
			ID:   "n1",
			Type: "fake.a",
			Params: map[string]any{
				"gamma": "{{ trigger.z }}",
				"alpha": "{{ trigger.x }}",
				"beta":  "{{ trigger.y }}",
			},
		}},
	}
	var first string
	for i := range 20 {
		res := e.Run(t.Context(), bob, def, node.Values{})
		if !errors.Is(res.Err, ErrMissingValue) {
			t.Fatalf("run %d: err = %v, want ErrMissingValue", i, res.Err)
		}
		if i == 0 {
			first = res.Err.Error()
		} else if res.Err.Error() != first {
			t.Fatalf("non-deterministic error: run %d got %q, first was %q", i, res.Err.Error(), first)
		}
		if !strings.Contains(first, `"alpha"`) {
			t.Fatalf("expected alphabetically first parameter alpha, got %q", first)
		}
	}
}
