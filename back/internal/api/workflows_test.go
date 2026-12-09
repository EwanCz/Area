package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// validWorkflow is a workflow of the nodes of nodetest.Registry that the
// description and the server both accept.
const validWorkflow = `{"name":"Mail me","definition":{"trigger":{"id":"trigger","type":"fake.opened"},` +
	`"reactions":[{"id":"node_1","type":"fake.send","params":{"to":"{{ trigger.author }}"}}]}}`

// storedWorkflowID is the id of the workflow bobWithAWorkflow stores, so a
// contract case can name it in its path.
const storedWorkflowID = "6f1d2b9e-3c4a-4e5f-8a7b-9c0d1e2f3a4b"

// workflowsServer serves a database of its own with the nodes of
// nodetest.Registry.
type workflowsServer struct {
	t  *testing.T
	db *gorm.DB
	h  http.Handler
}

func newWorkflowsServer(t *testing.T) *workflowsServer {
	t.Helper()
	db := dbtest.MigratedDB(t)
	return &workflowsServer{t: t, db: db, h: NewHandler(&Server{
		Users: users.NewStore(db), Workflows: workflows.NewStore(db), Nodes: nodetest.Registry(t),
	})}
}

// as signs name up, confirms the account and logs it in, and returns a
// handler that sends every request with its session.
func (s *workflowsServer) as(name string) http.Handler {
	s.t.Helper()
	signUp := fmt.Sprintf(`{"username":%q,"email":"%s@example.com","password":"password1"}`, name, name)
	if rec := postUsers(s.t, s.h, signUp); rec.Code != http.StatusCreated {
		s.t.Fatalf("sign-up of %s: status = %d; body %s", name, rec.Code, rec.Body)
	}
	// The confirmation route belongs to another issue: the test sets the
	// column it will set.
	if err := s.db.Exec("UPDATE users SET confirmed_at = now() WHERE username = ?", name).Error; err != nil {
		s.t.Fatal(err)
	}
	logIn := fmt.Sprintf(`{"username":%q,"password":"password1"}`, name)
	rec := send(s.t, s.h, http.MethodPost, "/api/sessions", logIn, nil)
	if rec.Code != http.StatusCreated {
		s.t.Fatalf("login of %s: status = %d; body %s", name, rec.Code, rec.Body)
	}
	return withSessionCookie(s.h, sessionCookieOf(s.t, rec).Value)
}

// create posts validWorkflow as h's user and returns the workflow answered.
func create(t *testing.T, h http.Handler) Workflow {
	t.Helper()
	rec := send(t, h, http.MethodPost, workflowsList, validWorkflow, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status = %d; body %s", rec.Code, rec.Body)
	}
	return decode[Workflow](t, rec.Body.String())
}

func decode[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	return v
}

// asBob serves bob, logged in, without any workflow.
func asBob(t *testing.T) http.Handler {
	t.Helper()
	return newWorkflowsServer(t).as("bob")
}

// bobWithAWorkflow serves bob, logged in, owning the workflow storedWorkflowID.
func bobWithAWorkflow(t *testing.T) http.Handler {
	t.Helper()
	s := newWorkflowsServer(t)
	h := s.as("bob")
	create(t, h)
	if err := s.db.Exec("UPDATE workflows SET id = ?", storedWorkflowID).Error; err != nil {
		t.Fatal(err)
	}
	return h
}

func TestCreateThenReadAWorkflow(t *testing.T) {
	t.Parallel()
	h := asBob(t)
	rec := send(t, h, http.MethodPost, workflowsList, validWorkflow, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	created := decode[Workflow](t, rec.Body.String())
	if loc := rec.Header().Get("Location"); loc != workflowsList+"/"+created.Id.String() {
		t.Errorf("Location = %q, want /api/workflows/%s", loc, created.Id)
	}
	if created.Name != "Mail me" || created.Enabled || len(created.Definition.Reactions) != 1 {
		t.Errorf("created = %+v; want Mail me, disabled, one reaction", created)
	}

	rec = send(t, h, http.MethodGet, workflowsList+"/"+created.Id.String(), "", nil)
	if rec.Code != http.StatusOK || decode[Workflow](t, rec.Body.String()).Name != "Mail me" {
		t.Errorf("GET: status = %d; body %s", rec.Code, rec.Body)
	}
}

func TestAnotherUserCanNeitherReadChangeNorDeleteAWorkflow(t *testing.T) {
	t.Parallel()
	s := newWorkflowsServer(t)
	bob, eve := s.as("bob"), s.as("eve")
	w := create(t, bob)
	path := workflowsList + "/" + w.Id.String()

	for _, c := range []struct {
		method, body string
		want         int
	}{
		{http.MethodGet, "", http.StatusNotFound},
		{http.MethodPut, `{"name":"Stolen","definition":{"trigger":{"id":"trigger","type":"fake.opened"},"reactions":[{"id":"node_1","type":"fake.send","params":{"to":"eve@example.com"}}]}}`, http.StatusNotFound},
		{http.MethodPatch, `{"enabled":true}`, http.StatusNotFound},
		{http.MethodDelete, "", http.StatusNoContent},
	} {
		rec := send(t, eve, c.method, path, c.body, nil)
		if rec.Code != c.want {
			t.Errorf("eve %s: status = %d, want %d; body %s", c.method, rec.Code, c.want, rec.Body)
		}
		if c.want == http.StatusNotFound && decodeProblem(t, rec, c.want).Code != "workflow.not_found" {
			t.Errorf("eve %s: body %s, want code workflow.not_found", c.method, rec.Body)
		}
	}
	rec := send(t, eve, http.MethodGet, workflowsList, "", nil)
	if page := decode[WorkflowPage](t, rec.Body.String()); page.Total != 0 || len(page.Items) != 0 {
		t.Errorf("eve lists %+v, want nothing", page)
	}

	// After all of eve's requests, bob's workflow is as he created it.
	rec = send(t, bob, http.MethodGet, path, "", nil)
	if got := decode[Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || got.Name != "Mail me" || got.Enabled {
		t.Errorf("bob reads status %d, %+v; want Mail me, disabled", rec.Code, got)
	}
}

func TestListPagesTheWorkflows(t *testing.T) {
	t.Parallel()
	h := asBob(t)
	for range 3 {
		create(t, h)
	}
	cases := map[string]struct {
		query      string
		wantStatus int
		wantItems  int
	}{
		"no parameter":           {"", http.StatusOK, 3},
		"a page of one":          {"?limit=1", http.StatusOK, 1},
		"the largest page":       {"?limit=100", http.StatusOK, 3},
		"the last item":          {"?limit=2&offset=2", http.StatusOK, 1},
		"past the last item":     {"?offset=3", http.StatusOK, 0},
		"a page of none":         {"?limit=0", http.StatusBadRequest, 0},
		"a page above the bound": {"?limit=101", http.StatusBadRequest, 0},
		"a negative offset":      {"?offset=-1", http.StatusBadRequest, 0},
		"a limit that is no int": {"?limit=ten", http.StatusBadRequest, 0},
	}
	for name, c := range cases {
		rec := send(t, h, http.MethodGet, workflowsList+c.query, "", nil)
		if c.wantStatus != http.StatusOK {
			if code := decodeProblem(t, rec, c.wantStatus).Code; code != "request.invalid_parameter" {
				t.Errorf("%s: code = %s, want request.invalid_parameter", name, code)
			}
			continue
		}
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200; body %s", name, rec.Code, rec.Body)
			continue
		}
		page := decode[WorkflowPage](t, rec.Body.String())
		if len(page.Items) != c.wantItems || page.Total != 3 {
			t.Errorf("%s: %d items, total %d; want %d items, total 3", name, len(page.Items), page.Total, c.wantItems)
		}
	}
}

func TestAUserWithoutWorkflowListsAnEmptyArray(t *testing.T) {
	t.Parallel()
	rec := send(t, asBob(t), http.MethodGet, workflowsList, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("status = %d; body %s; want 200 and \"items\":[]", rec.Code, rec.Body)
	}
}

func TestAnInvalidWorkflowIsRefusedWithEachRuleItBreaks(t *testing.T) {
	t.Parallel()
	h := asBob(t)
	body := `{"name":"","definition":{"trigger":{"id":"trigger","type":"fake.opened"},` +
		`"reactions":[{"id":"node_1","type":"fake.send","params":{}}]}}`
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		path := workflowsList
		if method == http.MethodPut {
			path += "/" + create(t, h).Id.String()
		}
		rec := send(t, h, method, path, body, nil)
		p := decodeProblem(t, rec, http.StatusUnprocessableEntity)
		if p.Code != "workflow.invalid" || len(p.Errors) != 2 {
			t.Fatalf("%s: problem %+v; want workflow.invalid with two errors", method, p)
		}
		name, to := p.Errors[0], p.Errors[1]
		if name.Field != "name" || name.Step != "" {
			t.Errorf("%s: first error %+v, want the field name without a step", method, name)
		}
		if to.Field != "to" || to.Step != "node_1" {
			t.Errorf("%s: second error %+v, want the field to of the step node_1", method, to)
		}
	}
	rec := send(t, h, http.MethodGet, workflowsList, "", nil)
	if page := decode[WorkflowPage](t, rec.Body.String()); page.Total != 1 || page.Items[0].Name != "Mail me" {
		t.Errorf("after the refusals the workflows are %+v; want only the one created, unchanged", page)
	}
}

func TestReplaceKeepsWhetherTheWorkflowIsEnabled(t *testing.T) {
	t.Parallel()
	h := asBob(t)
	path := workflowsList + "/" + create(t, h).Id.String()
	send(t, h, http.MethodPatch, path, `{"enabled":true}`, nil)
	replaced := strings.Replace(validWorkflow, "Mail me", "Mail me twice", 1)
	rec := send(t, h, http.MethodPut, path, replaced, nil)
	if got := decode[Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || got.Name != "Mail me twice" || !got.Enabled {
		t.Errorf("PUT: status = %d, %+v; want the new name, still enabled", rec.Code, got)
	}
}

func TestPatchSetsTheStateItIsGiven(t *testing.T) {
	t.Parallel()
	h := asBob(t)
	path := workflowsList + "/" + create(t, h).Id.String()
	// The same state twice gives the same answer, and an empty body changes
	// nothing.
	for _, c := range []struct {
		body string
		want bool
	}{{`{"enabled":true}`, true}, {`{"enabled":true}`, true}, {`{}`, true}, {`{"enabled":false}`, false}} {
		rec := send(t, h, http.MethodPatch, path, c.body, nil)
		if got := decode[Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || got.Enabled != c.want {
			t.Errorf("PATCH %s: status = %d, enabled %v; want %v", c.body, rec.Code, got.Enabled, c.want)
		}
	}
}

func TestDeleteTwiceSucceedsAndTheWorkflowIsGone(t *testing.T) {
	t.Parallel()
	h := asBob(t)
	path := workflowsList + "/" + create(t, h).Id.String()
	for range 2 {
		if rec := send(t, h, http.MethodDelete, path, "", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE: status = %d; body %s", rec.Code, rec.Body)
		}
	}
	if rec := send(t, h, http.MethodGet, path, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET after DELETE: status = %d, want 404", rec.Code)
	}
}
