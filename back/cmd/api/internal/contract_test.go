package api_test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/google/uuid"
	"golang.org/x/oauth2"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
)

// descriptionPath is back/openapi.yaml seen from this package. The test reads
// the committed file, the one the clients are generated from, so a handler
// cannot drift from the contract without a test saying so.
const descriptionPath = "../../../openapi.yaml"

// contractCase is one exchange back/openapi.yaml describes: a request the
// description allows, and the status the server must answer it with. An error
// response gets its case too: the description covers it, so the test calls it.
type contractCase struct {
	name   string
	method string
	// path is the whole path of the request, the /api prefix of the server
	// url of the description included.
	path string
	// body is the request body, empty for a request without one. It is sent as
	// contentType, application/json when that is empty.
	body        string
	contentType string
	// header holds the headers the route reads, such as the signature of a webhook.
	header http.Header
	// refusedByDescription marks a request the description does not allow,
	// sent on purpose to call the response that answers such a request (a
	// malformed body and its 400). The test checks the description refuses it,
	// where it fails on any other case the description refuses.
	refusedByDescription bool
	// handler serves the case. Nil serves it with an empty Server, which is
	// enough for a route answering before it reaches a dependency; a case whose
	// answer depends on stored data or on a failing database builds its own.
	handler func(t *testing.T) http.Handler
	// wantStatus is the status the description documents for this exchange. It
	// is read from the description, never copied from what the handler returned.
	wantStatus int
}

// documentedCases holds one case per response back/openapi.yaml documents.
// TestContractCoversEveryDocumentedResponse fails when a documented response
// has none, so a route added to the description cannot stay uncalled.
var documentedCases = []contractCase{
	{
		name:       "health of a process that serves requests",
		method:     http.MethodGet,
		path:       routes.BasePath + "/health",
		wantStatus: http.StatusOK,
	},
	{
		name:       "the description of the API this binary was built from",
		method:     http.MethodGet,
		path:       routes.BasePath + "/openapi.yaml",
		wantStatus: http.StatusOK,
	},
	{
		name:       "the catalogue of services this build registers",
		method:     http.MethodGet,
		path:       routes.BasePath + "/about.json",
		wantStatus: http.StatusOK,
	},
	{
		name:       "sign-up of a new account",
		method:     http.MethodPost,
		path:       routes.BasePath + "/users",
		body:       apitest.SignUpBody,
		handler:    apitest.EmptyDatabase,
		wantStatus: http.StatusCreated,
	},
	{
		name:                 "sign-up with a body that is not JSON",
		method:               http.MethodPost,
		path:                 routes.BasePath + "/users",
		body:                 `username=bob`,
		refusedByDescription: true,
		handler:              apitest.NoDatabase,
		wantStatus:           http.StatusBadRequest,
	},
	{
		name:   "sign-up with a username already taken",
		method: http.MethodPost,
		path:   routes.BasePath + "/users",
		body:   `{"username":"Bob","email":"other@example.com","password":"password1"}`,
		handler: func(t *testing.T) http.Handler {
			h, _ := apitest.SignedUp(t, true)
			return h
		},
		wantStatus: http.StatusConflict,
	},
	{
		// A space in the username is a rule of the server the schema does not
		// carry, so the description allows the request and the server refuses it.
		name:       "sign-up with a username holding a space",
		method:     http.MethodPost,
		path:       routes.BasePath + "/users",
		body:       `{"username":"bo b","email":"bob@example.com","password":"password1"}`,
		handler:    apitest.NoDatabase,
		wantStatus: http.StatusUnprocessableEntity,
	},
	{
		name:       "sign-up while the database fails",
		method:     http.MethodPost,
		path:       routes.BasePath + "/users",
		body:       apitest.SignUpBody,
		handler:    apitest.ClosedDatabase,
		wantStatus: http.StatusInternalServerError,
	},
	{
		name:   "confirmation with the token of the link",
		method: http.MethodPost,
		path:   routes.BasePath + "/account-confirmations",
		body:   apitest.ConfirmationBody,
		handler: func(t *testing.T) http.Handler {
			h, _ := apitest.PendingConfirmation(t)
			return h
		},
		wantStatus: http.StatusNoContent,
	},
	{
		name:                 "confirmation with a body that is not JSON",
		method:               http.MethodPost,
		path:                 routes.BasePath + "/account-confirmations",
		body:                 `token=x`,
		refusedByDescription: true,
		handler:              apitest.NoDatabase,
		wantStatus:           http.StatusBadRequest,
	},
	{
		name:       "confirmation with a token that names no link",
		method:     http.MethodPost,
		path:       routes.BasePath + "/account-confirmations",
		body:       apitest.ConfirmationBody,
		handler:    apitest.EmptyDatabase,
		wantStatus: http.StatusNotFound,
	},
	{
		name:       "confirmation while the database fails",
		method:     http.MethodPost,
		path:       routes.BasePath + "/account-confirmations",
		body:       apitest.ConfirmationBody,
		handler:    apitest.ClosedDatabase,
		wantStatus: http.StatusInternalServerError,
	},
	{
		name:       "a new link for an unknown account",
		method:     http.MethodPost,
		path:       routes.BasePath + "/confirmation-emails",
		body:       `{"email":"nobody@example.com"}`,
		handler:    apitest.EmptyDatabase,
		wantStatus: http.StatusAccepted,
	},
	{
		name:                 "a new link with a body that is not JSON",
		method:               http.MethodPost,
		path:                 routes.BasePath + "/confirmation-emails",
		body:                 `email=x`,
		refusedByDescription: true,
		handler:              apitest.NoDatabase,
		wantStatus:           http.StatusBadRequest,
	},
	{
		name:       "a new link while the database fails",
		method:     http.MethodPost,
		path:       routes.BasePath + "/confirmation-emails",
		body:       `{"email":"bob@example.com"}`,
		handler:    apitest.ClosedDatabase,
		wantStatus: http.StatusInternalServerError,
	},
	{
		name:   "login of a confirmed account",
		method: http.MethodPost,
		path:   routes.BasePath + "/sessions",
		body:   apitest.LogInBody,
		handler: func(t *testing.T) http.Handler {
			h, _ := apitest.LoggedIn(t)
			return h
		},
		wantStatus: http.StatusCreated,
	},
	{
		name:                 "login with a body that is not JSON",
		method:               http.MethodPost,
		path:                 routes.BasePath + "/sessions",
		body:                 `username=bob`,
		refusedByDescription: true,
		handler:              apitest.NoDatabase,
		wantStatus:           http.StatusBadRequest,
	},
	{
		name:       "login of an unknown username",
		method:     http.MethodPost,
		path:       routes.BasePath + "/sessions",
		body:       apitest.LogInBody,
		handler:    apitest.EmptyDatabase,
		wantStatus: http.StatusUnauthorized,
	},
	{
		name:   "login of an unconfirmed account",
		method: http.MethodPost,
		path:   routes.BasePath + "/sessions",
		body:   apitest.LogInBody,
		handler: func(t *testing.T) http.Handler {
			h, _ := apitest.SignedUp(t, true)
			return h
		},
		wantStatus: http.StatusForbidden,
	},
	{
		name:       "login while the database fails",
		method:     http.MethodPost,
		path:       routes.BasePath + "/sessions",
		body:       apitest.LogInBody,
		handler:    apitest.ClosedDatabase,
		wantStatus: http.StatusInternalServerError,
	},
	{
		name:   "account of the session",
		method: http.MethodGet,
		path:   routes.BasePath + "/users/me",
		handler: func(t *testing.T) http.Handler {
			h, login := apitest.LoggedIn(t)
			return apitest.WithSessionCookie(h, apitest.SessionCookie(t, login).Value)
		},
		wantStatus: http.StatusOK,
	},
	{
		name:       "account without a session",
		method:     http.MethodGet,
		path:       routes.BasePath + "/users/me",
		handler:    apitest.NoDatabase,
		wantStatus: http.StatusUnauthorized,
	},
	{
		name:   "account while the database fails",
		method: http.MethodGet,
		path:   routes.BasePath + "/users/me",
		handler: func(t *testing.T) http.Handler {
			return apitest.WithSessionCookie(apitest.ClosedDatabase(t), "any token")
		},
		wantStatus: http.StatusInternalServerError,
	},
	{
		name:       "logout without a session",
		method:     http.MethodDelete,
		path:       routes.BasePath + "/sessions/current",
		handler:    apitest.NoDatabase,
		wantStatus: http.StatusNoContent,
	},
	{
		name:   "logout while the database fails",
		method: http.MethodDelete,
		path:   routes.BasePath + "/sessions/current",
		handler: func(t *testing.T) http.Handler {
			return apitest.WithSessionCookie(apitest.ClosedDatabase(t), "any token")
		},
		wantStatus: http.StatusInternalServerError,
	},
	webhookCase("a signed event", "github", "ping", `{}`, signature(`{}`), http.StatusOK, nil),
	webhookCase("a signed body that is not JSON", "github", "ping", "payload=x", signature("payload=x"), http.StatusBadRequest, nil),
	webhookCase("a wrong signature", "github", "ping", `{}`, signature("other"), http.StatusUnauthorized, nil),
	webhookCase("a service with no webhook", "gitlab", "ping", `{}`, signature(`{}`), http.StatusNotFound, nil),
	webhookCase("a body one byte over 5 MiB", "github", "ping", strings.Repeat("a", 5*1024*1024+1),
		signature(strings.Repeat("a", 5*1024*1024+1)), http.StatusRequestEntityTooLarge, nil),
	webhookCase("an event that cannot be stored", "github", "pull_request", pullRequestOpened, signature(pullRequestOpened),
		http.StatusServiceUnavailable, errors.New("the database is down")),

	sessionCase("the workflows of a user", http.MethodGet, apitest.WorkflowsPath, "", apitest.AsBob, http.StatusOK),
	refusedCase("a page of no workflow", http.MethodGet, apitest.WorkflowsPath+"?limit=0", "", apitest.AsBob),
	sessionCase("the workflows without a session", http.MethodGet, apitest.WorkflowsPath, "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("the workflows while the database fails", http.MethodGet, apitest.WorkflowsPath, "", failingDatabase, http.StatusInternalServerError),

	sessionCase("a new valid workflow", http.MethodPost, apitest.WorkflowsPath, apitest.ValidWorkflow, apitest.AsBob, http.StatusCreated),
	refusedCase("a new workflow that is not JSON", http.MethodPost, apitest.WorkflowsPath, "name=x", apitest.NoDatabase),
	sessionCase("a new workflow without a session", http.MethodPost, apitest.WorkflowsPath, apitest.ValidWorkflow, apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("a new workflow of an unknown node type", http.MethodPost, apitest.WorkflowsPath, unknownNodeWorkflow, apitest.AsBob, http.StatusUnprocessableEntity),
	sessionCase("a new workflow while the database fails", http.MethodPost, apitest.WorkflowsPath, apitest.ValidWorkflow, failingDatabase, http.StatusInternalServerError),

	sessionCase("a workflow of the user", http.MethodGet, storedWorkflow, "", apitest.BobWithAWorkflow, http.StatusOK),
	refusedCase("a workflow id that is not a UUID", http.MethodGet, notAWorkflowID, "", apitest.NoDatabase),
	sessionCase("a workflow without a session", http.MethodGet, storedWorkflow, "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("a workflow the user does not have", http.MethodGet, storedWorkflow, "", apitest.AsBob, http.StatusNotFound),
	sessionCase("a workflow while the database fails", http.MethodGet, storedWorkflow, "", failingDatabase, http.StatusInternalServerError),

	sessionCase("a valid replacement", http.MethodPut, storedWorkflow, apitest.ValidWorkflow, apitest.BobWithAWorkflow, http.StatusOK),
	refusedCase("a replacement that is not JSON", http.MethodPut, storedWorkflow, "name=x", apitest.NoDatabase),
	sessionCase("a replacement without a session", http.MethodPut, storedWorkflow, apitest.ValidWorkflow, apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("a replacement of a workflow the user does not have", http.MethodPut, storedWorkflow, apitest.ValidWorkflow, apitest.AsBob, http.StatusNotFound),
	sessionCase("a replacement of an unknown node type", http.MethodPut, storedWorkflow, unknownNodeWorkflow, apitest.BobWithAWorkflow, http.StatusUnprocessableEntity),
	sessionCase("a replacement while the database fails", http.MethodPut, storedWorkflow, apitest.ValidWorkflow, failingDatabase, http.StatusInternalServerError),
	sessionCase("a replacement of an enabled workflow once its connection broke", http.MethodPut, storedWorkflow,
		apitest.WatchedWorkflow("w", "repo-8"), bobWatching("repo-7", enabledThenBroken), http.StatusConflict),
	sessionCase("a replacement of an enabled workflow while the service fails", http.MethodPut, storedWorkflow,
		apitest.WatchedWorkflow("w", "down"), bobWatching("repo-7", enabled), http.StatusBadGateway),
	sessionCase("a replacement of an enabled workflow by a source it may not watch", http.MethodPut, storedWorkflow,
		apitest.WatchedWorkflow("w", "hidden"), bobWatching("repo-7", enabled), http.StatusUnprocessableEntity),

	sessionCase("enabling a workflow", http.MethodPatch, storedWorkflow, `{"enabled":true}`, apitest.BobWithAWorkflow, http.StatusOK),
	refusedCase("enabling a workflow id that is not a UUID", http.MethodPatch, notAWorkflowID, `{"enabled":true}`, apitest.NoDatabase),
	sessionCase("enabling without a session", http.MethodPatch, storedWorkflow, `{"enabled":true}`, apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("enabling a workflow the user does not have", http.MethodPatch, storedWorkflow, `{"enabled":true}`, apitest.AsBob, http.StatusNotFound),
	sessionCase("enabling while the database fails", http.MethodPatch, storedWorkflow, `{"enabled":true}`, failingDatabase, http.StatusInternalServerError),
	sessionCase("enabling without the connection its trigger checks with", http.MethodPatch, storedWorkflow, `{"enabled":true}`,
		bobWatching("repo-7", none), http.StatusConflict),
	sessionCase("enabling a workflow whose trigger may not watch its source", http.MethodPatch, storedWorkflow, `{"enabled":true}`,
		bobWatching("hidden", connected), http.StatusUnprocessableEntity),
	sessionCase("enabling while the service of the trigger fails", http.MethodPatch, storedWorkflow, `{"enabled":true}`,
		bobWatching("down", connected), http.StatusBadGateway),
	sessionCase("enabling a workflow that watches a source", http.MethodPatch, storedWorkflow, `{"enabled":true}`,
		bobWatching("repo-7", connected), http.StatusOK),

	sessionCase("deleting a workflow", http.MethodDelete, storedWorkflow, "", apitest.BobWithAWorkflow, http.StatusNoContent),
	refusedCase("deleting a workflow id that is not a UUID", http.MethodDelete, notAWorkflowID, "", apitest.NoDatabase),
	sessionCase("deleting without a session", http.MethodDelete, storedWorkflow, "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("deleting while the database fails", http.MethodDelete, storedWorkflow, "", failingDatabase, http.StatusInternalServerError),

	sessionCase("the connections of a user", http.MethodGet, apitest.ConnectionsPath, "", bobWithABrokenConnection, http.StatusOK),
	sessionCase("the connections without a session", http.MethodGet, apitest.ConnectionsPath, "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("the connections while the database fails", http.MethodGet, apitest.ConnectionsPath, "", failingDatabase, http.StatusInternalServerError),

	sessionCase("connecting a service", http.MethodPost, apitest.ConnectionsPath, connectGitHub, bobWhoCanConnectGitHub, http.StatusAccepted),
	refusedCase("connecting with a body that is not JSON", http.MethodPost, apitest.ConnectionsPath, "service=github", apitest.NoDatabase),
	sessionCase("connecting without a session", http.MethodPost, apitest.ConnectionsPath, connectGitHub, apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("connecting a service this server does not know", http.MethodPost, apitest.ConnectionsPath, connectGitHub, apitest.AsBob, http.StatusUnprocessableEntity),
	sessionCase("connecting while the database fails", http.MethodPost, apitest.ConnectionsPath, connectGitHub, failingDatabase, http.StatusInternalServerError),

	sessionCase("a callback of a provider", http.MethodGet, githubCallback+"?state=x&code=x", "", bobWhoCanConnectGitHub, http.StatusSeeOther),
	// The server refuses a parameter sent twice, which the validator lets pass.
	sessionCase("a callback with two states", http.MethodGet, githubCallback+"?state=x&state=y", "", apitest.NoDatabase, http.StatusBadRequest),
	sessionCase("a callback of a service this server does not know", http.MethodGet, githubCallback, "", apitest.AsBob, http.StatusNotFound),
	sessionCase("a callback while the database fails", http.MethodGet, githubCallback, "", failingDatabase, http.StatusInternalServerError),

	sessionCase("the repositories of GitHub", http.MethodGet, githubRepositories+"?limit=2&offset=1", "", bobListing(listerStub{page: twoRepositories}), http.StatusOK),
	refusedCase("a page of no repository", http.MethodGet, githubRepositories+"?limit=0", "", bobListing(listerStub{})),
	sessionCase("the repositories without a session", http.MethodGet, githubRepositories, "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("the repositories without a connection to GitHub", http.MethodGet, githubRepositories, "", apitest.AsBob, http.StatusConflict),
	sessionCase("the repositories when GitHub refuses the token", http.MethodGet, githubRepositories, "", bobListing(listerStub{err: node.ErrTokenRefused}), http.StatusConflict),
	sessionCase("the repositories while GitHub fails", http.MethodGet, githubRepositories, "", bobListing(listerStub{err: errors.New("github answered 502")}), http.StatusBadGateway),
	sessionCase("the repositories while the database fails", http.MethodGet, githubRepositories, "", failingDatabase, http.StatusInternalServerError),

	sessionCase("disconnecting a service", http.MethodDelete, apitest.ConnectionsPath+"/secure", "", bobWithABrokenConnection, http.StatusNoContent),
	sessionCase("disconnecting without a session", http.MethodDelete, apitest.ConnectionsPath+"/secure", "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("disconnecting while the database fails", http.MethodDelete, apitest.ConnectionsPath+"/secure", "", failingDatabase, http.StatusInternalServerError),

	sessionCase("the runs of a workflow", http.MethodGet, storedWorkflowRuns, "", apitest.BobWithARun, http.StatusOK),
	refusedCase("a page of no run", http.MethodGet, storedWorkflowRuns+"?limit=0", "", apitest.BobWithAWorkflow),
	sessionCase("the runs without a session", http.MethodGet, storedWorkflowRuns, "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("the runs of a workflow the user does not have", http.MethodGet, storedWorkflowRuns, "", apitest.AsBob, http.StatusNotFound),
	sessionCase("the runs while the database fails", http.MethodGet, storedWorkflowRuns, "", failingDatabase, http.StatusInternalServerError),

	sessionCase("a run of the user", http.MethodGet, storedRun, "", apitest.BobWithARun, http.StatusOK),
	sessionCase("a run that failed at a node", http.MethodGet, storedRun, "", bobWithAFailedRun, http.StatusOK),
	sessionCase("the runs of a workflow, one failed", http.MethodGet, storedWorkflowRuns, "", bobWithAFailedRun, http.StatusOK),
	sessionCase("the workflows of a user, one ran", http.MethodGet, apitest.WorkflowsPath, "", bobWithAFailedRun, http.StatusOK),
	sessionCase("a workflow that ran", http.MethodGet, storedWorkflow, "", bobWithAFailedRun, http.StatusOK),
	refusedCase("a run id that is not a UUID", http.MethodGet, routes.BasePath+"/runs/not-a-uuid", "", apitest.NoDatabase),
	sessionCase("a run without a session", http.MethodGet, storedRun, "", apitest.NoDatabase, http.StatusUnauthorized),
	sessionCase("a run the user does not have", http.MethodGet, storedRun, "", apitest.BobWithAWorkflow, http.StatusNotFound),
	sessionCase("a run while the database fails", http.MethodGet, storedRun, "", failingDatabase, http.StatusInternalServerError),
}

// What bob did before a case of bobWatching.
const (
	none              = iota // nothing: secure is not connected
	connected                // connected secure
	enabled                  // connected secure and enabled the workflow
	enabledThenBroken        // enabled the workflow, then the connection broke
)

// bobWatching serves bob, logged in, owning the workflow StoredWorkflowID
// whose trigger watches source, after he did state.
func bobWatching(source string, state int) func(*testing.T) http.Handler {
	return func(t *testing.T) http.Handler {
		s, _ := apitest.ServeWatching(t)
		bob, _ := s.BobWith(apitest.WatchedWorkflow("w", source))
		if state != none {
			s.Connect("bob", "secure")
		}
		if state >= enabled {
			if rec := apitest.Send(t, bob, http.MethodPatch, storedWorkflow, `{"enabled":true}`, nil); rec.Code != http.StatusOK {
				t.Fatalf("enable: status = %d; body %s", rec.Code, rec.Body)
			}
		}
		if state == enabledThenBroken {
			s.Break("bob", "provider.refused")
		}
		return bob
	}
}

// bobWithAFailedRun serves bob, logged in, whose run StoredRunID failed at
// its second node: its answer holds every member of a run and of its steps.
func bobWithAFailedRun(t *testing.T) http.Handler {
	s := apitest.NewWorkflowsServer(t)
	h := s.BobWithARun()
	s.FinishRun(apitest.FailedRun)
	return h
}

// bobWithABrokenConnection serves bob, logged in, whose connection to the
// service secure is broken: its answer holds every member of a connection.
func bobWithABrokenConnection(t *testing.T) http.Handler {
	s := apitest.NewWorkflowsServer(t)
	h := s.As("bob")
	s.Connect("bob", "secure")
	s.Break("bob", "provider.refused")
	return h
}

const (
	connectGitHub      = `{"service":"github"}`
	githubCallback     = apitest.ConnectionsPath + "/github/callback"
	githubRepositories = apitest.ConnectionsPath + "/github/repositories"
)

// twoRepositories holds every member of a page of repositories.
var twoRepositories = connectors.RepositoryPage{
	Items: []connectors.Repository{{FullName: "octo-org/hello", ID: 71, InstallationID: 7}, {FullName: "octo-org/world", ID: 72, InstallationID: 7}},
	Total: 3,
}

// listerStub answers a page or an error, whatever it is asked.
type listerStub struct {
	page connectors.RepositoryPage
	err  error
}

func (l listerStub) List(context.Context, node.Input, int, int) (connectors.RepositoryPage, error) {
	return l.page, l.err
}

// bobListing serves bob, logged in and connected to github, by a server whose
// GitHub is lister.
func bobListing(lister listerStub) func(*testing.T) http.Handler {
	return func(t *testing.T) http.Handler {
		s := apitest.ServeWorkflows(t, server.Server{GitHubRepositories: lister})
		bob := s.As("bob")
		s.Connect("bob", "github")
		return bob
	}
}

// bobWhoCanConnectGitHub serves bob, logged in, by a server that connects github.
func bobWhoCanConnectGitHub(t *testing.T) http.Handler {
	return apitest.ServeWorkflows(t, server.Server{
		OAuth2:    map[string]*oauth2.Config{"github": {RedirectURL: "http://localhost:8080" + githubCallback}},
		ReturnURL: "http://localhost:5173/services",
	}).As("bob")
}

// The paths of the workflow cases.
const (
	storedWorkflow     = apitest.WorkflowsPath + "/" + apitest.StoredWorkflowID
	notAWorkflowID     = apitest.WorkflowsPath + "/not-a-uuid"
	storedWorkflowRuns = storedWorkflow + "/runs"
	storedRun          = routes.BasePath + "/runs/" + apitest.StoredRunID
)

// unknownNodeWorkflow is a workflow the description allows and the server
// refuses: its trigger names a node type no node registered.
const unknownNodeWorkflow = `{"name":"x","definition":{"trigger":{"id":"trigger","type":"fake.nope"}}}`

// failingDatabase serves a session cookie to a server whose database is closed.
func failingDatabase(t *testing.T) http.Handler {
	return apitest.WithSessionCookie(apitest.ClosedDatabase(t), "any token")
}

// sessionCase is a request the description allows to a route that needs a
// session.
func sessionCase(name, method, path, body string, handler func(*testing.T) http.Handler, want int) contractCase {
	return contractCase{name: name, method: method, path: path, body: body, handler: handler, wantStatus: want}
}

// refusedCase is a request the description refuses, sent to call the 400
// that answers it.
func refusedCase(name, method, path, body string, handler func(*testing.T) http.Handler) contractCase {
	c := sessionCase(name, method, path, body, handler, http.StatusBadRequest)
	c.refusedByDescription = true
	return c
}

const (
	contractSecret    = "contract secret"
	pullRequestOpened = `{"action":"opened","number":7,"installation":{"id":42},"repository":{"id":6001,"full_name":"EwanCz/Area"},` +
		`"pull_request":{"id":1001,"title":"Add hooks","html_url":"https://github.com/EwanCz/Area/pull/7","draft":false,` +
		`"user":{"login":"octocat"},"base":{"ref":"main"}}}`
)

// signature is X-Hub-Signature-256 for body, signed with contractSecret.
func signature(body string) string {
	mac := hmac.New(sha256.New, []byte(contractSecret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// storeResult is an EventStore that stores nothing and answers err.
type storeResult struct{ err error }

func (s storeResult) Save(context.Context, *events.Event) (bool, error) { return s.err == nil, s.err }

// webhookCase is a delivery of body to POST /webhooks/{service}, the way GitHub
// sends it: the description declares the payload as bytes.
func webhookCase(name, service, event, body, signature string, status int, storeErr error) contractCase {
	return contractCase{
		name:        "webhook: " + name,
		method:      http.MethodPost,
		path:        routes.BasePath + "/webhooks/" + service,
		body:        body,
		contentType: "application/octet-stream",
		header:      http.Header{"X-Hub-Signature-256": {signature}, "X-GitHub-Event": {event}},
		handler: func(*testing.T) http.Handler {
			return server.NewHandler(&server.Server{
				Receivers: connectors.Receivers(func(string) string { return contractSecret }),
				Events:    storeResult{err: storeErr},
			})
		},
		wantStatus: status,
	}
}

// validationOptions makes the validator refuse everything the description does
// not allow.
//
// IncludeResponseStatus is what gives this test its teeth: without it
// ValidateResponse returns nil for a status the description does not document
// ("By default, status that is not documented is allowed", in
// openapi3filter/validate_response.go), so an undocumented 500 would pass.
// MultiError reports every difference of one response instead of the first.
// RejectWhenRequestBodyNotSpecified refuses a body sent to a route that
// describes none.
var validationOptions = &openapi3filter.Options{
	IncludeResponseStatus:             true,
	MultiError:                        true,
	RejectWhenRequestBodyNotSpecified: true,
	// This test checks the shape of the exchanges, not authorization: a case
	// sends what its route requires, and the routes that refuse a missing or
	// wrong credential are tested where that rule lives. Without this function
	// every case of a route carrying a security requirement fails as
	// unauthenticated, whatever it sent.
	AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
	// kin-openapi checks only the formats byte, date and date-time
	// (openapi3/schema_formats.go): uuid is checked with the parser the
	// generated server reads an id with.
	SchemaValidationOptions: []openapi3.SchemaValidationOption{
		openapi3.WithStringFormatValidator("uuid", openapi3.NewCallbackValidator(func(s string) error {
			_, err := uuid.Parse(s)
			return err
		})),
	},
}

// TestContract calls every case of documentedCases on the handler the server
// really serves, and checks the request and the response against
// back/openapi.yaml. A response the description does not allow fails the test,
// naming the route and the difference.
func TestContract(t *testing.T) {
	router := newContractRouter(t, apitest.LoadDescription(t, descriptionPath))

	for _, tt := range documentedCases {
		t.Run(tt.name, func(t *testing.T) {
			handler := server.NewHandler(&server.Server{})
			if tt.handler != nil {
				handler = tt.handler(t)
			}
			req := newContractRequest(tt)

			route, pathParams, err := router.FindRoute(req)
			if err != nil {
				t.Fatalf("%s %s: openapi.yaml describes no such route: %v", tt.method, tt.path, err)
			}
			requestInput := &openapi3filter.RequestValidationInput{
				Request:    req,
				PathParams: pathParams,
				Route:      route,
				Options:    validationOptions,
			}
			// ValidateRequest reads the body and puts it back through
			// req.GetBody, so the handler below still receives it.
			err = openapi3filter.ValidateRequest(t.Context(), requestInput)
			switch {
			case tt.refusedByDescription && err == nil:
				t.Fatalf("%s %s: openapi.yaml allows this request, so it cannot call the %d response",
					tt.method, tt.path, tt.wantStatus)
			case tt.refusedByDescription:
				// The refused validation may have read the body without
				// putting it back: the handler gets a fresh request.
				req = newContractRequest(tt)
				requestInput.Request = req
			case err != nil:
				t.Fatalf("%s %s: the request does not match openapi.yaml: %v", tt.method, tt.path, err)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("%s %s: status = %d, want %d; body: %s",
					tt.method, tt.path, rec.Code, tt.wantStatus, rec.Body.String())
			}
			// Checked against the status the handler really answered, not
			// against wantStatus, so an undocumented status is reported as
			// such instead of as a body that does not match another response.
			err = openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
				RequestValidationInput: requestInput,
				Status:                 rec.Code,
				Header:                 rec.Header(),
				Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
				Options:                validationOptions,
			})
			if err != nil {
				t.Errorf("%s %s: the %d response does not match openapi.yaml: %v",
					tt.method, tt.path, rec.Code, err)
			}
		})
	}
}

// TestContractCoversEveryDocumentedResponse checks that documentedCases calls
// every response back/openapi.yaml documents. Without it, a route or a status
// added to the description would leave TestContract green while checking
// nothing about it, and "a test fails when the implementation and the
// description disagree" would quietly stop holding for that route.
func TestContractCoversEveryDocumentedResponse(t *testing.T) {
	doc := apitest.LoadDescription(t, descriptionPath)
	router := newContractRouter(t, doc)

	called := make(map[string]bool, len(documentedCases))
	for _, c := range documentedCases {
		// The matched route carries the templated path of the description
		// (/workflows/{id}), which the concrete path of the case cannot give.
		route, _, err := router.FindRoute(newContractRequest(c))
		if err != nil {
			t.Errorf("case %q: openapi.yaml describes no %s %s: %v", c.name, c.method, c.path, err)
			continue
		}
		called[responseKey(route.Method, route.Path, c.wantStatus)] = true
	}

	var missing []string
	for path, item := range doc.Paths.Map() {
		for method, operation := range item.Operations() {
			for status := range operation.Responses.Map() {
				code, err := strconv.Atoi(status)
				if err != nil {
					// "default", "4XX" and the like name no single status a
					// case could ask for: a route documents explicit codes.
					t.Errorf("%s %s: openapi.yaml answers %q; document each status with its own code",
						method, path, status)
					continue
				}
				if !called[responseKey(method, path, code)] {
					missing = append(missing, fmt.Sprintf("%s %s -> %d", method, path, code))
				}
			}
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		t.Errorf("no case of documentedCases calls these responses of openapi.yaml:\n\t%s",
			strings.Join(missing, "\n\t"))
	}
}

func responseKey(method, path string, status int) string {
	return fmt.Sprintf("%s %s %d", method, path, status)
}

func newContractRequest(c contractCase) *http.Request {
	var req *http.Request
	if c.body == "" {
		req = httptest.NewRequest(c.method, c.path, nil)
	} else {
		req = httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		req.Header.Set("Content-Type", cmp.Or(c.contentType, "application/json"))
	}
	for name, values := range c.header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	return req
}

// newContractRouter matches a request against the paths of the description,
// under the server url it declares.
func newContractRouter(t *testing.T, doc *openapi3.T) routers.Router {
	t.Helper()
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		t.Fatalf("routing the paths of %s: %v", descriptionPath, err)
	}
	return router
}
