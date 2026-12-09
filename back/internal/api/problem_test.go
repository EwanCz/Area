package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// problemOf decodes rec as a problem document, failing t unless it is sent as
// application/problem+json.
func problemOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got)
	}
	var p map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return p
}

func ptr(s string) *string { return &s }

// The expected bodies come from RFC 9457 and back/openapi.yaml: the type is
// urn:area:problem: then the code, the title is the phrase of the status, and
// errors appears only when fields were refused. The 401 and 422 codes are not
// in the enum yet: the routes that answer them add them.
func TestErrorsAreProblemDocuments(t *testing.T) {
	answer := func(err error) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		writeProblem(rec, httptest.NewRequest(http.MethodGet, "/api/x", nil), err)
		return rec
	}
	route := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		NewHandler(&Server{}).ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}
	tests := map[string]struct {
		rec  *httptest.ResponseRecorder
		want map[string]any
	}{
		"401": {answer(NewError(http.StatusUnauthorized, ProblemCode("auth.session_required"), "No session.")), map[string]any{
			"type": "urn:area:problem:auth.session_required", "title": "Unauthorized", "status": 401.0,
			"code": "auth.session_required", "detail": "No session.",
		}},
		"404 of an unknown route": {route(http.MethodGet, "/api/nope"), map[string]any{
			"type": "urn:area:problem:route.not_found", "title": "Not Found", "status": 404.0,
			"code": "route.not_found", "detail": "No route GET /api/nope.",
		}},
		"422 naming the fields": {answer(NewError(http.StatusUnprocessableEntity, ProblemCode("workflow.invalid"), "The workflow breaks 2 rules.",
			ProblemField{Step: ptr("node_1"), Field: ptr("to"), Detail: "is required"},
			ProblemField{Detail: "a workflow needs at least one reaction"},
		)), map[string]any{
			"type": "urn:area:problem:workflow.invalid", "title": "Unprocessable Entity", "status": 422.0,
			"code": "workflow.invalid", "detail": "The workflow breaks 2 rules.",
			"errors": []any{
				map[string]any{"step": "node_1", "field": "to", "detail": "is required"},
				map[string]any{"detail": "a workflow needs at least one reaction"},
			},
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if want := int(tt.want["status"].(float64)); tt.rec.Code != want {
				t.Errorf("status = %d, want %d", tt.rec.Code, want)
			}
			if got := problemOf(t, tt.rec); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("body = %v\nwant   %v", got, tt.want)
			}
		})
	}
}

func TestAnUnexpectedErrorIsA500ThatHidesItsCause(t *testing.T) {
	rec := httptest.NewRecorder()
	cause := errors.New(`connecting to postgres://area:hunter2@db/area: refused`)
	writeProblem(rec, httptest.NewRequest(http.MethodGet, "/api/x", nil), cause)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "hunter2") || strings.Contains(body, "postgres") {
		t.Errorf("the body leaks the cause: %s", body)
	}
	if p := problemOf(t, rec); p["code"] != "server.internal" {
		t.Errorf("code = %v, want server.internal", p["code"])
	}
}

func TestAWrappedErrorKeepsItsProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	err := errors.Join(errors.New("reading a workflow"), NewError(http.StatusNotFound, ProblemCode("workflow.not_found"), "No such workflow."))
	writeProblem(rec, httptest.NewRequest(http.MethodGet, "/api/x", nil), err)
	if p := problemOf(t, rec); rec.Code != http.StatusNotFound || p["code"] != "workflow.not_found" {
		t.Errorf("answered %d %v, want 404 workflow.not_found", rec.Code, p["code"])
	}
}
