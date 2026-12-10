package apitest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorm.io/gorm"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// WorkflowsPath is the path of the workflows of the session's user.
const WorkflowsPath = "/api/workflows"

// ValidWorkflow is a workflow of the nodes of nodetest.Registry that the
// description and the server both accept.
const ValidWorkflow = `{"name":"Mail me","definition":{"trigger":{"id":"trigger","type":"fake.opened"},` +
	`"reactions":[{"id":"node_1","type":"fake.send","params":{"to":"{{ trigger.author }}"}}]}}`

// StoredWorkflowID is the id of the workflow BobWithAWorkflow stores, so a
// contract case can name it in its path.
const StoredWorkflowID = "6f1d2b9e-3c4a-4e5f-8a7b-9c0d1e2f3a4b"

// WorkflowsServer serves a database of its own with the nodes of
// nodetest.Registry.
type WorkflowsServer struct {
	t  *testing.T
	db *gorm.DB
	h  http.Handler
}

// NewWorkflowsServer returns a WorkflowsServer whose database holds nothing.
func NewWorkflowsServer(t *testing.T) *WorkflowsServer {
	t.Helper()
	db := dbtest.MigratedDB(t)
	return &WorkflowsServer{t: t, db: db, h: server.NewHandler(&server.Server{
		Users: users.NewStore(db), Workflows: workflows.NewStore(db), Nodes: nodetest.Registry(t),
	})}
}

// As signs name up, confirms the account and logs it in, and returns a
// handler that sends every request with its session.
func (s *WorkflowsServer) As(name string) http.Handler {
	s.t.Helper()
	signUp := fmt.Sprintf(`{"username":%q,"email":"%s@example.com","password":"password1"}`, name, name)
	if rec := PostUsers(s.t, s.h, signUp); rec.Code != http.StatusCreated {
		s.t.Fatalf("sign-up of %s: status = %d; body %s", name, rec.Code, rec.Body)
	}
	// The confirmation route belongs to another issue: the test sets the
	// column it will set.
	if err := s.db.Exec("UPDATE users SET confirmed_at = now() WHERE username = ?", name).Error; err != nil {
		s.t.Fatal(err)
	}
	logIn := fmt.Sprintf(`{"username":%q,"password":"password1"}`, name)
	rec := Send(s.t, s.h, http.MethodPost, "/api/sessions", logIn, nil)
	if rec.Code != http.StatusCreated {
		s.t.Fatalf("login of %s: status = %d; body %s", name, rec.Code, rec.Body)
	}
	return WithSessionCookie(s.h, SessionCookie(s.t, rec).Value)
}

// CreateWorkflow posts ValidWorkflow as h's user and returns the answer.
func CreateWorkflow(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	rec := Send(t, h, http.MethodPost, WorkflowsPath, ValidWorkflow, nil)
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
	s := NewWorkflowsServer(t)
	h := s.As("bob")
	CreateWorkflow(t, h)
	if err := s.db.Exec("UPDATE workflows SET id = ?", StoredWorkflowID).Error; err != nil {
		t.Fatal(err)
	}
	return h
}
