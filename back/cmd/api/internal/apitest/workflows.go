package apitest

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// WorkflowsPath is the path of the workflows of the session's user.
const WorkflowsPath = "/api/workflows"

// ConnectionsPath is the path of the connections of the session's user.
const ConnectionsPath = "/api/connections"

// ValidWorkflow is a workflow of the nodes of nodetest.Registry that the
// description and the server both accept.
const ValidWorkflow = `{"name":"Mail me","definition":{"trigger":{"id":"trigger","type":"fake.opened"},` +
	`"reactions":[{"id":"node_1","type":"fake.send","params":{"to":"{{ trigger.author }}"}}]}}`

// StoredWorkflowID is the id of the workflow BobWithAWorkflow stores, so a
// contract case can name it in its path.
const StoredWorkflowID = "6f1d2b9e-3c4a-4e5f-8a7b-9c0d1e2f3a4b"

// WorkflowsServer serves a database of its own.
type WorkflowsServer struct {
	t    *testing.T
	db   *gorm.DB
	runs *runs.Store
	h    http.Handler
}

// NewWorkflowsServer returns a WorkflowsServer whose database holds nothing,
// with the nodes of nodetest.Registry.
func NewWorkflowsServer(t *testing.T) *WorkflowsServer {
	t.Helper()
	return ServeWorkflows(t, server.Server{Nodes: nodetest.Registry(t)})
}

// ServeWorkflows returns a WorkflowsServer of s, whose stores it sets to a
// database that holds nothing.
func ServeWorkflows(t *testing.T, s server.Server) *WorkflowsServer {
	t.Helper()
	db := dbtest.MigratedDB(t)
	runStore, err := runs.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	s.Users, s.Workflows, s.Runs, s.Connections = dbtest.UserStore(t, db), workflows.NewStore(db), runStore, dbtest.Connections(t, db)
	return &WorkflowsServer{t: t, db: db, runs: runStore, h: server.NewHandler(&s)}
}

// Handler serves requests without a session.
func (s *WorkflowsServer) Handler() http.Handler { return s.h }

// Exec runs an SQL statement on the database of the server: what no route
// does yet, or a failure of the database.
func (s *WorkflowsServer) Exec(sql string, values ...any) {
	s.t.Helper()
	if err := s.db.Exec(sql, values...).Error; err != nil {
		s.t.Fatal(err)
	}
}

// AccessToken is the access token of every connection Connect stores.
const AccessToken = "access-secret"

// Connect connects the user named name to service, without its provider.
func (s *WorkflowsServer) Connect(name, service string) {
	s.t.Helper()
	var user users.User
	if err := s.db.Where("username = ?", name).Take(&user).Error; err != nil {
		s.t.Fatal(err)
	}
	refresh := "refresh-secret"
	c := connections.Connection{UserID: user.ID, Service: service, AccessToken: AccessToken, RefreshToken: &refresh}
	if _, err := dbtest.Connections(s.t, s.db).Save(s.t.Context(), c); err != nil {
		s.t.Fatal(err)
	}
}

// Watches returns what the enabled workflows of the database watch, one
// "<workflow name>: <service> <subscription> <resource>" per row, sorted.
func (s *WorkflowsServer) Watches() []string {
	s.t.Helper()
	var rows []string
	err := s.db.Raw(`SELECT w.name || ': ' || s.service || ' ' || s.subscription || ' ' || s.resource
		FROM workflow_watches s JOIN workflows w ON w.id = s.workflow_id ORDER BY 1`).Scan(&rows).Error
	if err != nil {
		s.t.Fatal(err)
	}
	return rows
}

// Cursors returns the keys that have a poll cursor, one "<service> <subscription>"
// per row, sorted.
func (s *WorkflowsServer) Cursors() []string {
	s.t.Helper()
	var rows []string
	if err := s.db.Raw("SELECT service || ' ' || subscription FROM poll_cursors ORDER BY 1").Scan(&rows).Error; err != nil {
		s.t.Fatal(err)
	}
	return rows
}

// Break marks every connection of the user named name as broken by reason.
func (s *WorkflowsServer) Break(name, reason string) {
	s.t.Helper()
	s.Exec("UPDATE connections SET broken_reason = ? WHERE user_id = (SELECT id FROM users WHERE username = ?)", reason, name)
}

// As signs name up, confirms the account and logs it in, and returns a
// handler that sends every request with its session.
func (s *WorkflowsServer) As(name string) http.Handler {
	s.t.Helper()
	signUp := fmt.Sprintf(`{"username":%q,"email":"%s@example.com","password":"password1"}`, name, name)
	if rec := PostUsers(s.t, s.h, signUp); rec.Code != http.StatusCreated {
		s.t.Fatalf("sign-up of %s: status = %d; body %s", name, rec.Code, rec.Body)
	}
	// These tests are about workflows: the column the link sets is set
	// directly, rather than through an email.
	s.Exec("UPDATE users SET confirmed_at = now() WHERE username = ?", name)
	logIn := fmt.Sprintf(`{"username":%q,"password":"password1"}`, name)
	rec := Send(s.t, s.h, http.MethodPost, "/api/sessions", logIn, nil)
	if rec.Code != http.StatusCreated {
		s.t.Fatalf("login of %s: status = %d; body %s", name, rec.Code, rec.Body)
	}
	return WithSessionCookie(s.h, SessionCookie(s.t, rec).Value)
}

// WatchedWorkflow is a valid workflow named name whose trigger, of
// nodetest.WatchRegistry, watches source.
func WatchedWorkflow(name, source string) string {
	return fmt.Sprintf(`{"name":%q,"definition":{"trigger":{"id":"trigger","type":"secure.watched","params":{"source":%q}},`+
		`"reactions":[{"id":"node_1","type":"fake.send","params":{"to":"x"}}]}}`, name, source)
}

// ServeWatching returns a WorkflowsServer of the nodes of
// nodetest.WatchRegistry, which accepts the token of Connect, and the calls
// of its trigger secure.watched.
func ServeWatching(t *testing.T) (*WorkflowsServer, *atomic.Int32) {
	t.Helper()
	nodes, calls := nodetest.WatchRegistry(t, AccessToken)
	return ServeWorkflows(t, server.Server{Nodes: nodes}), calls
}

// CreateWatched posts WatchedWorkflow(name, source) as h's user and returns
// the path of the workflow.
func CreateWatched(t *testing.T, h http.Handler, name, source string) string {
	t.Helper()
	return create(t, h, WatchedWorkflow(name, source)).Header().Get("Location")
}

// CreateWorkflow posts ValidWorkflow as h's user and returns the answer.
func CreateWorkflow(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	return create(t, h, ValidWorkflow)
}

// create posts the workflow body as h's user and returns the answer.
func create(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := Send(t, h, http.MethodPost, WorkflowsPath, body, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status = %d; body %s", rec.Code, rec.Body)
	}
	return rec
}

// AsBob serves bob, logged in, without any workflow.
func AsBob(t *testing.T) http.Handler {
	t.Helper()
	return NewWorkflowsServer(t).As("bob")
}

// BobWithAWorkflow serves bob, logged in, owning the workflow StoredWorkflowID.
func BobWithAWorkflow(t *testing.T) http.Handler {
	t.Helper()
	h, _ := NewWorkflowsServer(t).BobWith(ValidWorkflow)
	return h
}

// BobWith logs bob in, stores the workflow body for him as StoredWorkflowID,
// and returns his handler and that workflow.
func (s *WorkflowsServer) BobWith(body string) (http.Handler, workflows.Workflow) {
	s.t.Helper()
	h := s.As("bob")
	create(s.t, h, body)
	s.Exec("UPDATE workflows SET id = ?", StoredWorkflowID)
	var w workflows.Workflow
	if err := s.db.Take(&w, "id = ?", StoredWorkflowID).Error; err != nil {
		s.t.Fatal(err)
	}
	return h, w
}

// StoredRunID is the id of the run BobWithARun stores.
const StoredRunID = "0b5e7c1a-2d3f-4a6b-9c8d-7e6f5a4b3c2d"

// RunTriggerData is what the trigger of the run of BobWithARun published.
var RunTriggerData = map[string]any{"author": "octocat"}

// BobWithARun serves bob, logged in, owning the workflow StoredWorkflowID and
// one queued run of it, StoredRunID, recorded as a trigger records one.
func BobWithARun(t *testing.T) http.Handler {
	t.Helper()
	return NewWorkflowsServer(t).BobWithARun()
}

// BobWithARun is the function BobWithARun on s, so that other users can log
// in to the same server.
func (s *WorkflowsServer) BobWithARun() http.Handler {
	s.t.Helper()
	h, w := s.BobWith(ValidWorkflow)
	r, _, err := s.runs.Create(s.t.Context(), w, nil, RunTriggerData)
	if err != nil {
		s.t.Fatal(err)
	}
	s.Exec("UPDATE runs SET id = ? WHERE id = ?", StoredRunID, r.ID)
	return h
}

// FailedRun is a run of ValidWorkflow that failed at its second node: its
// trigger, node_1 that succeeded, then node_2 that failed.
var FailedRun = engine.Result{Status: engine.StatusFailed, Err: errors.New(`step "node_2": boom`), Steps: []engine.StepResult{
	{ID: "trigger", Type: "fake.opened", Keys: node.Values{"author": "octocat"}},
	{ID: "node_1", Type: "fake.send", Params: node.Values{"to": "octocat"}, Keys: node.Values{"id": "42"}},
	{ID: "node_2", Type: "fake.send", Params: node.Values{"to": "eve"}, Err: errors.New("boom")},
}}

// FinishRun ends the run StoredRunID with res, as the worker ends a run it
// executed.
func (s *WorkflowsServer) FinishRun(res engine.Result) {
	s.t.Helper()
	id := uuid.MustParse(StoredRunID)
	if _, err := s.runs.Start(s.t.Context(), id); err != nil {
		s.t.Fatal(err)
	}
	if err := s.runs.Finish(s.t.Context(), id, res); err != nil {
		s.t.Fatal(err)
	}
}
