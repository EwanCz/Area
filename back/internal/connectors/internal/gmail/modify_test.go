package gmail

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

func TestModifyEmailKeepsTheNodeContract(t *testing.T) {
	nodetest.Conformance(t, NewModifyEmail())
}

func TestModifyEmailValidate(t *testing.T) {
	atLimit := strings.Repeat("é", maxLabelRunes)
	cases := map[string]struct {
		params node.Values
		want   []node.FieldError
	}{
		"nothing given":            {node.Values{}, []node.FieldError{{Param: "message_id", Message: "is required"}}},
		"a label":                  {node.Values{"message_id": "m1", "add_label": "handled"}, nil},
		"mark as read":             {node.Values{"message_id": "m1", "mark_as_read": true}, nil},
		"both":                     {node.Values{"message_id": "m1", "add_label": "handled", "mark_as_read": true}, nil},
		"references":               {node.Values{"message_id": "{{ trigger.message_id }}", "add_label": "{{ trigger.from }}"}, nil},
		"a reference for the flag": {node.Values{"message_id": "m1", "mark_as_read": "{{ trigger.read }}", "add_label": "x"}, nil},
		"neither":                  {node.Values{"message_id": "m1"}, []node.FieldError{{Param: "add_label", Message: "is required unless mark_as_read is true"}}},
		"flag false only":          {node.Values{"message_id": "m1", "mark_as_read": false}, []node.FieldError{{Param: "add_label", Message: "is required unless mark_as_read is true"}}},
		"empty label only":         {node.Values{"message_id": "m1", "add_label": ""}, []node.FieldError{{Param: "add_label", Message: "is required unless mark_as_read is true"}}},
		"a blank label":            {node.Values{"message_id": "m1", "add_label": "  "}, []node.FieldError{{Param: "add_label", Message: "is empty"}}},
		"label at the limit":       {node.Values{"message_id": "m1", "add_label": atLimit}, nil},
		"label one over":           {node.Values{"message_id": "m1", "add_label": atLimit + "x"}, []node.FieldError{{Param: "add_label", Message: "is longer than 225 characters"}}},
		"a NUL in the label":       {node.Values{"message_id": "m1", "add_label": "a\u0000b"}, []node.FieldError{{Param: "add_label", Message: "holds the character U+0000, which cannot be stored"}}},
		"a number for the label":   {node.Values{"message_id": "m1", "add_label": 3.0}, []node.FieldError{{Param: "add_label", Message: "is a number, must be a string"}}},
		"a word for the flag":      {node.Values{"message_id": "m1", "add_label": "x", "mark_as_read": "maybe"}, []node.FieldError{{Param: "mark_as_read", Message: "is neither true nor false"}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := NewModifyEmail().Validate(c.params); !slices.Equal(got, c.want) {
				t.Errorf("Validate() = %v, want %v", got, c.want)
			}
		})
	}
}

// modifyGmail answers the two calls of the reaction and records the paths it
// was asked for, with the body of each modify.
type modifyGmail struct {
	server  *httptest.Server
	paths   []string
	bodies  []map[string][]string
	modify  int    // status of the modify call
	answer  string // body of the modify call
	rawPath string
}

func newModifyGmail(t *testing.T, status int, answer string) *modifyGmail {
	t.Helper()
	g := &modifyGmail{modify: status, answer: answer}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.paths = append(g.paths, r.Method+" "+r.URL.EscapedPath())
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("Authorization = %q, want the token of the user", r.Header.Get("Authorization"))
		}
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"labels":[{"id":"INBOX","name":"INBOX"},{"id":"Label_7","name":"Handled"}]}`)
			return
		}
		var body map[string][]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		g.bodies = append(g.bodies, body)
		w.WriteHeader(g.modify)
		_, _ = io.WriteString(w, g.answer)
	}))
	t.Cleanup(g.server.Close)
	return g
}

func (g *modifyGmail) node() ModifyEmail { return ModifyEmail{baseURL: g.server.URL} }

const modified = `{"id":"m1","threadId":"t1","labelIds":["INBOX","Label_7"]}`

func TestModifyEmailLabelsAndMarksAsReadInOneCall(t *testing.T) {
	g := newModifyGmail(t, http.StatusOK, modified)
	out, err := g.node().Execute(t.Context(), input(node.Values{"message_id": "m1", "add_label": "handled", "mark_as_read": true}))
	if err != nil {
		t.Fatal(err)
	}
	if want := (node.Values{"message_id": "m1", "labels": "INBOX,Label_7"}); !mapsEqual(out, want) {
		t.Errorf("published %v, want %v", out, want)
	}
	if want := []string{"GET /labels", "POST /messages/m1/modify"}; !slices.Equal(g.paths, want) {
		t.Errorf("calls = %v, want %v", g.paths, want)
	}
	body := g.bodies[0]
	if !slices.Equal(body["addLabelIds"], []string{"Label_7"}) || !slices.Equal(body["removeLabelIds"], []string{"UNREAD"}) {
		t.Errorf("modify body = %v, want the id of the label (found whatever its case) and UNREAD removed", body)
	}
}

func TestModifyEmailWithOneChangeSendsOnlyThatOne(t *testing.T) {
	g := newModifyGmail(t, http.StatusOK, modified)
	if _, err := g.node().Execute(t.Context(), input(node.Values{"message_id": "m1", "mark_as_read": true})); err != nil {
		t.Fatal(err)
	}
	if want := []string{"POST /messages/m1/modify"}; !slices.Equal(g.paths, want) {
		t.Errorf("calls = %v, want %v: no label asked, so no list of labels", g.paths, want)
	}
	if _, ok := g.bodies[0]["addLabelIds"]; ok {
		t.Errorf("modify body = %v, want no label to add", g.bodies[0])
	}
}

// A second run asks Gmail for the same change and Gmail answers the same.
func TestModifyEmailTwiceSendsTheSameChange(t *testing.T) {
	g := newModifyGmail(t, http.StatusOK, modified)
	params := node.Values{"message_id": "m1", "add_label": "Handled", "mark_as_read": true}
	for range 2 {
		if _, err := g.node().Execute(t.Context(), input(params)); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.bodies) != 2 || !slices.Equal(g.bodies[0]["addLabelIds"], g.bodies[1]["addLabelIds"]) {
		t.Errorf("bodies = %v, want the same change twice", g.bodies)
	}
}

// The check that the label exists runs before the write it protects.
func TestModifyEmailNeverCreatesNorWritesWithAMissingLabel(t *testing.T) {
	g := newModifyGmail(t, http.StatusOK, modified)
	_, err := g.node().Execute(t.Context(), input(node.Values{"message_id": "m1", "add_label": "nope", "mark_as_read": true}))
	if !errors.Is(err, errLabelNotFound) {
		t.Fatalf("error = %v, want errLabelNotFound", err)
	}
	if len(g.bodies) != 0 {
		t.Errorf("Gmail received %d modify calls, want none: the email must stay unread", len(g.bodies))
	}
}

func TestModifyEmailOfADeletedMessageFailsWithItsCode(t *testing.T) {
	g := newModifyGmail(t, http.StatusNotFound, `{"error":{"errors":[{"reason":"notFound"}]}}`)
	_, err := g.node().Execute(t.Context(), input(node.Values{"message_id": "gone", "mark_as_read": true}))
	if !errors.Is(err, errMessageNotFound) {
		t.Fatalf("error = %v, want errMessageNotFound", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Errorf("error %q holds the token", err)
	}
}

func TestModifyEmailOtherAnswersAreNotTakenForAMissingMessage(t *testing.T) {
	g := newModifyGmail(t, http.StatusServiceUnavailable, `{}`)
	_, err := g.node().Execute(t.Context(), input(node.Values{"message_id": "m1", "mark_as_read": true}))
	if err == nil || errors.Is(err, errMessageNotFound) {
		t.Errorf("error = %v, want a failure that is not errMessageNotFound", err)
	}
}

func TestModifyEmailRefusesWhatAReferenceResolvedTo(t *testing.T) {
	for name, params := range map[string]node.Values{
		"an empty id":      {"message_id": "", "mark_as_read": true},
		"a NUL in the id":  {"message_id": "a\u0000b", "mark_as_read": true},
		"a blank label":    {"message_id": "m1", "add_label": "  "},
		"a NUL label":      {"message_id": "m1", "add_label": "a\u0000b"},
		"a label too long": {"message_id": "m1", "add_label": strings.Repeat("x", maxLabelRunes+1)},
		"no change":        {"message_id": "m1"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newModifyGmail(t, http.StatusOK, modified)
			if _, err := g.node().Execute(t.Context(), input(params)); err == nil {
				t.Error("Execute succeeded, want an error")
			}
			if len(g.paths) != 0 {
				t.Errorf("Gmail was called %v, want no call", g.paths)
			}
		})
	}
}

// An id substituted at run time cannot leave the path of the message.
func TestModifyEmailEscapesTheIDInThePath(t *testing.T) {
	g := newModifyGmail(t, http.StatusOK, `{"id":"a/../labels"}`)
	if _, err := g.node().Execute(t.Context(), input(node.Values{"message_id": "a/../labels", "mark_as_read": true})); err != nil {
		t.Fatal(err)
	}
	if want := "POST /messages/a%2F..%2Flabels/modify"; g.paths[0] != want {
		t.Errorf("call = %q, want %q", g.paths[0], want)
	}
}

func mapsEqual(a, b node.Values) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
