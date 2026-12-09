package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/EwanCz/Area/back/internal/users"
)

// basePath prefixes every route of back/openapi.yaml, as its server URL
// declares, so a proxy in front of the web client and the API can send /api to
// the API and everything else to the web client.
const basePath = "/api"

// maxBodyBytes bounds a request body, so a client cannot make the server read
// and decode an unbounded one. A longer body fails to decode and answers 400.
const maxBodyBytes = 64 << 10

// Server implements the operations of back/openapi.yaml.
type Server struct {
	Users *users.Store
}

// NewHandler returns the HTTP handler that routes every operation of
// back/openapi.yaml, under basePath, to s.
func NewHandler(s *Server) http.Handler {
	strict := NewStrictHandlerWithOptions(s, []StrictMiddlewareFunc{s.requireSession}, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  malformedRequest,
		ResponseErrorHandlerFunc: internalError,
	})
	return http.MaxBytesHandler(HandlerWithOptions(strict, StdHTTPServerOptions{BaseURL: basePath}), maxBodyBytes)
}

// GetHealth answers as soon as the API process serves requests. It checks no
// dependency yet.
func (s *Server) GetHealth(context.Context, GetHealthRequestObject) (GetHealthResponseObject, error) {
	return GetHealth200JSONResponse{Status: Pass}, nil
}

// malformedRequest answers a body the generated code could not decode.
func malformedRequest(w http.ResponseWriter, _ *http.Request, err error) {
	writeProblem(w, Problem{
		Type: ProblemMalformedRequest, Code: CodeMalformedRequest, Title: "Malformed request", Status: http.StatusBadRequest,
		Detail: new(err.Error()),
	})
}

// internalError logs err and answers without it: its text may name tables,
// queries or values the client must not see.
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeProblem(w, Problem{
		Type: ProblemInternal, Code: CodeInternal, Title: "Internal error", Status: http.StatusInternalServerError,
	})
}

// invalidField is the answer to a field that breaks its rule.
func invalidField(e *users.ValidationError) InvalidFieldApplicationProblemPlusJSONResponse {
	return InvalidFieldApplicationProblemPlusJSONResponse{
		Type: ProblemInvalidField, Code: CodeInvalidField, Title: "Invalid field", Status: http.StatusUnprocessableEntity,
		Field: new(e.Field), Detail: new(e.Error()),
	}
}

// writeProblem answers p outside the generated responses, which only the
// operations themselves can return.
func writeProblem(w http.ResponseWriter, p Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}
