package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/webhook"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// basePath prefixes every route of back/openapi.yaml, as its server URL
// declares, so a proxy in front of the web client and the API can send /api to
// the API and everything else to the web client.
const basePath = "/api"

// webhooksPath prefixes the routes the services call, not the clients.
const webhooksPath = basePath + "/webhooks/"

// maxBodyBytes bounds a request body, so a client cannot make the server read
// and decode an unbounded one. A longer body fails to decode and answers 400.
const maxBodyBytes = 64 << 10

// Server implements the operations of back/openapi.yaml.
type Server struct {
	Receivers map[string]webhook.Receiver // by service id
	Events    EventStore                  // used only when a receiver exists
	Users     *users.Store
	Workflows *workflows.Store
	Nodes     *node.Registry // the node types a workflow may use
}

// NewHandler returns the HTTP handler that routes every operation of
// back/openapi.yaml, under basePath, to s. Every error it answers is a problem
// document: an unknown route or method, a body or a parameter it cannot read,
// and the error a handler returns.
func NewHandler(s *Server) http.Handler {
	mux := http.NewServeMux()
	strict := NewStrictHandlerWithOptions(s, []StrictMiddlewareFunc{withHeader, s.requireSession}, StrictHTTPServerOptions{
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
	routes := answerUnmatched(mux)
	limited := http.MaxBytesHandler(routes, maxBodyBytes)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A webhook body is read whole to check its signature and bounded by its
		// handler at maxWebhookBody: a service pushes more than a client sends.
		if strings.HasPrefix(r.URL.Path, webhooksPath) {
			routes.ServeHTTP(w, r)
			return
		}
		limited.ServeHTTP(w, r)
	})
}

// GetHealth answers as soon as the API process serves requests. It checks no
// dependency yet.
func (s *Server) GetHealth(context.Context, GetHealthRequestObject) (GetHealthResponseObject, error) {
	return GetHealth200JSONResponse{Status: Pass}, nil
}
