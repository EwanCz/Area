package api

import (
	"context"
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
// back/openapi.yaml, under basePath, to s. Every error it answers is a problem
// document: an unknown route or method, a body or a parameter it cannot read,
// and the error a handler returns.
func NewHandler(s *Server) http.Handler {
	mux := http.NewServeMux()
	strict := NewStrictHandlerWithOptions(s, []StrictMiddlewareFunc{s.requireSession}, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, r, NewError(http.StatusBadRequest, CodeRequestMalformed, err.Error()))
		},
		ResponseErrorHandlerFunc: writeProblem,
	})
	HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL:    basePath,
		BaseRouter: mux,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, r, NewError(http.StatusBadRequest, CodeRequestInvalidParameter, err.Error()))
		},
	})
	return http.MaxBytesHandler(answerUnmatched(mux), maxBodyBytes)
}

// GetHealth answers as soon as the API process serves requests. It checks no
// dependency yet.
func (s *Server) GetHealth(context.Context, GetHealthRequestObject) (GetHealthResponseObject, error) {
	return GetHealth200JSONResponse{Status: Pass}, nil
}
