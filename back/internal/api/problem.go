package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// The codes this package answers with; other packages pass their own, such as
// "workflow.not_found". Each code is listed in the Problem schema of
// back/openapi.yaml, the key the clients translate.
const (
	codeMalformed        = "request.malformed"
	codeInvalidParameter = "request.invalid_parameter"
	codeRouteNotFound    = "route.not_found"
	codeMethodNotAllowed = "method.not_allowed"
	codeInternal         = "server.internal"
)

// Error is what a handler returns to answer with a problem document (RFC 9457)
// instead of a 500:
//
//	return nil, api.NewError(http.StatusNotFound, "workflow.not_found", "No workflow "+id.String()+".")
//
// Any other error a handler returns answers 500 server.internal; its text is
// logged, never sent.
type Error struct {
	Status int
	Code   string // lowercase words joined by dots: a domain, then a cause
	Detail string // English, for developers; never a stack trace, SQL or a secret
	Fields []ProblemField
}

// NewError returns the error answered with status, code and detail, and one
// entry of "errors" per field refused.
func NewError(status int, code, detail string, fields ...ProblemField) *Error {
	return &Error{Status: status, Code: code, Detail: detail, Fields: fields}
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

// writeProblem answers err as a problem document. It is the only code that
// writes an error body.
func writeProblem(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		e = NewError(http.StatusInternalServerError, codeInternal, "The server failed to answer; the cause is logged.")
	}
	p := Problem{Type: AboutBlank, Title: http.StatusText(e.Status), Status: e.Status, Code: e.Code, Detail: e.Detail}
	if len(e.Fields) > 0 {
		p.Errors = &e.Fields
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(e.Status)
	if err := json.NewEncoder(w).Encode(p); err != nil {
		slog.WarnContext(r.Context(), "writing a problem", "err", err)
	}
}

// answerUnmatched sends every request to mux, except those mux answers itself
// with a plain-text 404 or 405: those get a problem document, and the Allow
// header of the 405.
func answerUnmatched(mux *http.ServeMux) http.Handler {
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
			writeProblem(w, r, NewError(http.StatusMethodNotAllowed, codeMethodNotAllowed,
				fmt.Sprintf("%s accepts %s, not %s.", r.URL.Path, allow, r.Method)))
			return
		}
		writeProblem(w, r, NewError(http.StatusNotFound, codeRouteNotFound,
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
