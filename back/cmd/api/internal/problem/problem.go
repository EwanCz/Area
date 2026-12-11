// Package problem answers every error of the API as a problem document (RFC 9457).
package problem

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/EwanCz/Area/back/internal/api"
)

// typePrefix starts the type of every problem; the code ends it, so each code
// is its own problem type, as RFC 9457 ties extension members to a type.
const typePrefix = "urn:area:problem:"

// Error is what a handler returns to answer with a problem document (RFC 9457)
// instead of a 500:
//
//	return nil, problem.New(http.StatusNotFound, api.CodeWorkflowNotFound, "No workflow "+id.String()+".")
//
// The code is a constant generated from the enum of the Problem schema in
// back/openapi.yaml: a new code, such as CodeWorkflowNotFound above, is added
// there before a handler answers it.
// Any other error a handler returns answers 500 server.internal; its text is
// logged, never sent.
type Error struct {
	Status int
	Code   api.ProblemCode
	Detail string // English, for developers; never a stack trace, SQL or a secret
	Fields []api.ProblemField
}

// New returns the error answered with status, code and detail, and one
// entry of "errors" per field refused.
func New(status int, code api.ProblemCode, detail string, fields ...api.ProblemField) *Error {
	return &Error{Status: status, Code: code, Detail: detail, Fields: fields}
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Detail }

// Write answers err as a problem document. It is the only code that
// writes an error body.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		e = New(http.StatusInternalServerError, api.CodeServerInternal, "The server failed to answer; the cause is logged.")
	}
	p := api.Problem{Type: typePrefix + string(e.Code), Title: http.StatusText(e.Status), Status: e.Status, Code: e.Code, Detail: e.Detail}
	if len(e.Fields) > 0 {
		p.Errors = &e.Fields
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(e.Status)
	if err := json.NewEncoder(w).Encode(p); err != nil {
		slog.WarnContext(r.Context(), "writing a problem", "err", err)
	}
}

// AnswerUnmatched sends every request to mux, except those mux answers itself
// with a plain-text 404 or 405: those get a problem document, and the Allow
// header of the 405.
func AnswerUnmatched(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		// With no pattern, mux's handler is its 404, or its 405 that sets Allow.
		probe := statusProbe{header: http.Header{}}
		h.ServeHTTP(&probe, r)
		if probe.status == http.StatusMethodNotAllowed {
			allow := probe.header.Get("Allow")
			w.Header().Set("Allow", allow)
			Write(w, r, New(http.StatusMethodNotAllowed, api.CodeMethodNotAllowed,
				fmt.Sprintf("%s accepts %s, not %s.", r.URL.Path, allow, r.Method)))
			return
		}
		Write(w, r, New(http.StatusNotFound, api.CodeRouteNotFound,
			fmt.Sprintf("No route %s %s.", r.Method, r.URL.Path)))
	})
}

// statusProbe records the status and headers a handler writes, and drops its
// body.
type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header         { return p.header }
func (p *statusProbe) Write(b []byte) (int, error) { return len(b), nil }
func (p *statusProbe) WriteHeader(status int)      { p.status = status }
