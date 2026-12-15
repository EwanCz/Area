// Package api serves the operations of back/openapi.yaml, whose handlers are in
// routes, one package per group.
package api

import (
	"net/http"
	"strings"

	"github.com/swaggest/swgui/v5emb"
	"golang.org/x/oauth2"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes/about"
	connectionroutes "github.com/EwanCz/Area/back/cmd/api/internal/routes/connections"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes/health"
	runroutes "github.com/EwanCz/Area/back/cmd/api/internal/routes/runs"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes/sessions"
	userroutes "github.com/EwanCz/Area/back/cmd/api/internal/routes/users"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes/webhooks"
	workflowroutes "github.com/EwanCz/Area/back/cmd/api/internal/routes/workflows"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/webhook"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// webhooksPath prefixes the routes the services call, not the clients.
const webhooksPath = routes.BasePath + "/webhooks/"

// maxBodyBytes bounds a request body, so a client cannot make the server read
// and decode an unbounded one. A longer body fails to decode and answers 400.
const maxBodyBytes = 64 << 10

// Server holds what the operations of back/openapi.yaml depend on.
type Server struct {
	Receivers   map[string]webhook.Receiver // by service id
	Events      webhooks.EventStore         // used only when a receiver exists
	Users       *users.Store
	Workflows   *workflows.Store
	Runs        *runs.Store
	Nodes       *node.Registry // the node types a workflow may use
	Connections *connections.Store
	Revokers    map[string]connections.Revoker // by service id
	// OAuth2 holds the clients of the services users connect, by service id,
	// and ReturnURL the address of the services screen of the web client.
	OAuth2    map[string]*oauth2.Config
	ReturnURL string
	// GitHubRepositories lists the repositories a user reaches at GitHub
	// (connectors.GitHubRepositories).
	GitHubRepositories connectionroutes.RepositoryLister
	// HTTP is the shared client of every call to a third party
	// (httpclient.New); nil gets httpclient.Default.
	HTTP *http.Client
}

// The handlers of each group, named apart so that operations can embed them all.
type (
	aboutHandler       = about.Handler
	connectionsHandler = connectionroutes.Handler
	healthHandler      = health.Handler
	runsHandler        = runroutes.Handler
	sessionsHandler    = sessions.Handler
	usersHandler       = userroutes.Handler
	webhooksHandler    = webhooks.Handler
	workflowsHandler   = workflowroutes.Handler
)

// operations implements every operation of back/openapi.yaml by embedding the
// handler of each group: a new group is embedded here.
type operations struct {
	aboutHandler
	connectionsHandler
	healthHandler
	runsHandler
	sessionsHandler
	usersHandler
	webhooksHandler
	workflowsHandler
}

// NewHandler returns the HTTP handler that routes every operation of
// back/openapi.yaml, under /api, to s. Every error it answers is a problem
// document: an unknown route or method, a body or a parameter it cannot read,
// and the error a handler returns.
func NewHandler(s *Server) http.Handler {
	client := s.HTTP
	if client == nil {
		client = httpclient.Default()
	}
	mux := http.NewServeMux()
	// As the worker builds it: a refresh locks the row of its connection, so
	// the two never refresh one token at once.
	tokens := connections.NewTokens(s.Connections, s.OAuth2, client)
	ops := operations{
		connectionsHandler: connectionroutes.Handler{
			Store: s.Connections, Revokers: s.Revokers,
			Authorizer: connections.NewAuthorizer(s.Connections, s.OAuth2, client), ReturnURL: s.ReturnURL,
			Tokens: tokens, Repositories: s.GitHubRepositories, HTTP: client,
		},
		runsHandler:     runroutes.Handler{Runs: s.Runs, Workflows: s.Workflows},
		sessionsHandler: sessions.Handler{Store: s.Users},
		usersHandler:    userroutes.Handler{Store: s.Users},
		webhooksHandler: webhooks.Handler{Receivers: s.Receivers, Events: s.Events},
		workflowsHandler: workflowroutes.Handler{
			Store: s.Workflows, Nodes: s.Nodes, Connections: s.Connections, Runs: s.Runs,
			Tokens: tokens.Token, HTTP: client,
		},
	}
	strict := api.NewStrictHandlerWithOptions(ops, []api.StrictMiddlewareFunc{webhooks.WithHeader, session.Require(s.Users)}, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			problem.Write(w, r, problem.New(http.StatusBadRequest, api.CodeRequestMalformed, err.Error()))
		},
		ResponseErrorHandlerFunc: problem.Write,
	})
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseURL:    routes.BasePath,
		BaseRouter: mux,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			problem.Write(w, r, problem.New(http.StatusBadRequest, api.CodeRequestInvalidParameter, err.Error()))
		},
	})
	// Swagger UI and its files, embedded in the binary, reading the description
	// from GET /api/openapi.yaml. It sits outside /api, being no operation of
	// the API, and on the same address so that "Try it out" sends the session
	// cookie.
	mux.Handle("GET /docs/", v5emb.New("AREA API", routes.BasePath+"/openapi.yaml", "/docs/"))
	matched := problem.AnswerUnmatched(mux)
	limited := http.MaxBytesHandler(matched, maxBodyBytes)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A webhook body is read whole to check its signature and bounded by its
		// handler at 5 MiB: a service pushes more than a client sends.
		if strings.HasPrefix(r.URL.Path, webhooksPath) {
			matched.ServeHTTP(w, r)
			return
		}
		limited.ServeHTTP(w, r)
	})
}
