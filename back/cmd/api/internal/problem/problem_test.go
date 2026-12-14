package problem_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/internal/api"
)

func ptr(s string) *string { return &s }

// The expected bodies come from RFC 9457 and back/openapi.yaml: the type is
// urn:area:problem: then the code, the title is the phrase of the status, and
// errors appears only when fields were refused. The 401 and 422 codes are not
// in the enum yet: the routes that answer them add them.
func TestErrorsAreProblemDocuments(t *testing.T) {
	answer := func(err error) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		problem.Write(rec, httptest.NewRequest(http.MethodGet, "/api/x", nil), err)
		return rec
	}
	route := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		server.NewHandler(&server.Server{}).ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}
	tests := map[string]struct {
		rec  *httptest.ResponseRecorder
		want map[string]any
	}{
		"401": {answer(problem.New(http.StatusUnauthorized, api.ProblemCode("auth.session_required"), "No session.")), map[string]any{
			"type": "urn:area:problem:auth.session_required", "title": "Unauthorized", "status": 401.0,
			"code": "auth.session_required", "detail": "No session.",
		}},
		"404 of an unknown route": {route(http.MethodGet, "/api/nope"), map[string]any{
			"type": "urn:area:problem:route.not_found", "title": "Not Found", "status": 404.0,
			"code": "route.not_found", "detail": "No route GET /api/nope.",
		}},
		"422 naming the fields": {answer(problem.New(http.StatusUnprocessableEntity, api.ProblemCode("workflow.invalid"), "The workflow breaks 2 rules.",
			api.ProblemField{Step: ptr("node_1"), Field: ptr("to"), Detail: "is required"},
			api.ProblemField{Detail: "a workflow needs at least one reaction"},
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
			if got := apitest.Problem(t, tt.rec); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("body = %v\nwant   %v", got, tt.want)
			}
		})
	}
}

func TestAnUnexpectedErrorIsA500ThatHidesItsCause(t *testing.T) {
	rec := httptest.NewRecorder()
	cause := errors.New(`connecting to postgres://area:hunter2@db/area: refused`)
	problem.Write(rec, httptest.NewRequest(http.MethodGet, "/api/x", nil), cause)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "hunter2") || strings.Contains(body, "postgres") {
		t.Errorf("the body leaks the cause: %s", body)
	}
	if p := apitest.Problem(t, rec); p["code"] != "server.internal" {
		t.Errorf("code = %v, want server.internal", p["code"])
	}
}

func TestAWrappedErrorKeepsItsProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	err := errors.Join(errors.New("reading a workflow"), problem.New(http.StatusNotFound, api.ProblemCode("workflow.not_found"), "No such workflow."))
	problem.Write(rec, httptest.NewRequest(http.MethodGet, "/api/x", nil), err)
	if p := apitest.Problem(t, rec); rec.Code != http.StatusNotFound || p["code"] != "workflow.not_found" {
		t.Errorf("answered %d %v, want 404 workflow.not_found", rec.Code, p["code"])
	}
}
