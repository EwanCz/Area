package workflows_test

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

// create posts apitest.ValidWorkflow as h's user and returns the workflow
// answered.
func create(t *testing.T, h http.Handler) api.Workflow {
	t.Helper()
	rec := apitest.CreateWorkflow(t, h)
	return apitest.Decode[api.Workflow](t, rec.Body.String())
}

func TestCreateThenReadAWorkflow(t *testing.T) {
	t.Parallel()
	h := apitest.AsBob(t)
	rec := apitest.Send(t, h, http.MethodPost, apitest.WorkflowsPath, apitest.ValidWorkflow, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	created := apitest.Decode[api.Workflow](t, rec.Body.String())
	if loc := rec.Header().Get("Location"); loc != apitest.WorkflowsPath+"/"+created.Id.String() {
		t.Errorf("Location = %q, want /api/workflows/%s", loc, created.Id)
	}
	if created.Name != "Mail me" || created.Enabled || len(created.Definition.Reactions) != 1 {
		t.Errorf("created = %+v; want Mail me, disabled, one reaction", created)
	}

	rec = apitest.Send(t, h, http.MethodGet, apitest.WorkflowsPath+"/"+created.Id.String(), "", nil)
	if rec.Code != http.StatusOK || apitest.Decode[api.Workflow](t, rec.Body.String()).Name != "Mail me" {
		t.Errorf("GET: status = %d; body %s", rec.Code, rec.Body)
	}
}

func TestAnotherUserCanNeitherReadChangeNorDeleteAWorkflow(t *testing.T) {
	t.Parallel()
	s := apitest.NewWorkflowsServer(t)
	bob, eve := s.As("bob"), s.As("eve")
	w := create(t, bob)
	path := apitest.WorkflowsPath + "/" + w.Id.String()

	for _, c := range []struct {
		method, body string
		want         int
	}{
		{http.MethodGet, "", http.StatusNotFound},
		{http.MethodPut, `{"name":"Stolen","definition":{"trigger":{"id":"trigger","type":"fake.opened"},"reactions":[{"id":"node_1","type":"fake.send","params":{"to":"eve@example.com"}}]}}`, http.StatusNotFound},
		{http.MethodPatch, `{"enabled":true}`, http.StatusNotFound},
		{http.MethodDelete, "", http.StatusNoContent},
	} {
		rec := apitest.Send(t, eve, c.method, path, c.body, nil)
		if rec.Code != c.want {
			t.Errorf("eve %s: status = %d, want %d; body %s", c.method, rec.Code, c.want, rec.Body)
		}
		if c.want == http.StatusNotFound && apitest.DecodeProblem(t, rec, c.want).Code != "workflow.not_found" {
			t.Errorf("eve %s: body %s, want code workflow.not_found", c.method, rec.Body)
		}
	}
	rec := apitest.Send(t, eve, http.MethodGet, apitest.WorkflowsPath, "", nil)
	if page := apitest.Decode[api.WorkflowPage](t, rec.Body.String()); page.Total != 0 || len(page.Items) != 0 {
		t.Errorf("eve lists %+v, want nothing", page)
	}

	// After all of eve's requests, bob's workflow is as he created it.
	rec = apitest.Send(t, bob, http.MethodGet, path, "", nil)
	if got := apitest.Decode[api.Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || got.Name != "Mail me" || got.Enabled {
		t.Errorf("bob reads status %d, %+v; want Mail me, disabled", rec.Code, got)
	}
}

func TestListPagesTheWorkflows(t *testing.T) {
	t.Parallel()
	h := apitest.AsBob(t)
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
		rec := apitest.Send(t, h, http.MethodGet, apitest.WorkflowsPath+c.query, "", nil)
		if c.wantStatus != http.StatusOK {
			if code := apitest.DecodeProblem(t, rec, c.wantStatus).Code; code != "request.invalid_parameter" {
				t.Errorf("%s: code = %s, want request.invalid_parameter", name, code)
			}
			continue
		}
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200; body %s", name, rec.Code, rec.Body)
			continue
		}
		page := apitest.Decode[api.WorkflowPage](t, rec.Body.String())
		if len(page.Items) != c.wantItems || page.Total != 3 {
			t.Errorf("%s: %d items, total %d; want %d items, total 3", name, len(page.Items), page.Total, c.wantItems)
		}
	}
}

func TestAUserWithoutWorkflowListsAnEmptyArray(t *testing.T) {
	t.Parallel()
	rec := apitest.Send(t, apitest.AsBob(t), http.MethodGet, apitest.WorkflowsPath, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("status = %d; body %s; want 200 and \"items\":[]", rec.Code, rec.Body)
	}
}

func TestAnInvalidWorkflowIsRefusedWithEachRuleItBreaks(t *testing.T) {
	t.Parallel()
	h := apitest.AsBob(t)
	body := `{"name":"","definition":{"trigger":{"id":"trigger","type":"fake.opened"},` +
		`"reactions":[{"id":"node_1","type":"fake.send","params":{}}]}}`
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		path := apitest.WorkflowsPath
		if method == http.MethodPut {
			path += "/" + create(t, h).Id.String()
		}
		rec := apitest.Send(t, h, method, path, body, nil)
		p := apitest.DecodeProblem(t, rec, http.StatusUnprocessableEntity)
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
	rec := apitest.Send(t, h, http.MethodGet, apitest.WorkflowsPath, "", nil)
	if page := apitest.Decode[api.WorkflowPage](t, rec.Body.String()); page.Total != 1 || page.Items[0].Name != "Mail me" {
		t.Errorf("after the refusals the workflows are %+v; want only the one created, unchanged", page)
	}
}

// A client must not make the server build an answer out of proportion with the
// request: each error repeats the step id and the parameter name it chose.
func TestARefusalStaysSmallWhateverTheWorkflowHolds(t *testing.T) {
	t.Parallel()
	h := apitest.AsBob(t)
	long, references := strings.Repeat("<", 30000), strings.Repeat("{{}}", 4000)
	cases := map[string]string{
		"a long step id":        `{"id":"` + long + `","type":"x","params":{"p":"` + references + `"}}`,
		"a long parameter name": `{"id":"trigger","type":"x","params":{"` + long + `":"` + references + `"}}`,
	}
	for name, trigger := range cases {
		body := `{"name":"x","definition":{"trigger":` + trigger + `}}`
		rec := apitest.Send(t, h, http.MethodPost, apitest.WorkflowsPath, body, nil)
		size := rec.Body.Len()
		if size > 256<<10 { // four times the largest request; not decoded, it may be hundreds of MiB
			t.Errorf("%s: a request of %d bytes is answered with %d bytes", name, len(body), size)
			continue
		}
		if p := apitest.DecodeProblem(t, rec, http.StatusUnprocessableEntity); p.Code != "workflow.invalid" || len(p.Errors) != 100 {
			t.Errorf("%s: code %s with %d errors, want workflow.invalid with 100", name, p.Code, len(p.Errors))
		}
	}
}

func TestReplaceKeepsWhetherTheWorkflowIsEnabled(t *testing.T) {
	t.Parallel()
	h := apitest.AsBob(t)
	path := apitest.WorkflowsPath + "/" + create(t, h).Id.String()
	apitest.Send(t, h, http.MethodPatch, path, `{"enabled":true}`, nil)
	replaced := strings.Replace(apitest.ValidWorkflow, "Mail me", "Mail me twice", 1)
	rec := apitest.Send(t, h, http.MethodPut, path, replaced, nil)
	if got := apitest.Decode[api.Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || got.Name != "Mail me twice" || !got.Enabled {
		t.Errorf("PUT: status = %d, %+v; want the new name, still enabled", rec.Code, got)
	}
}

func TestPatchSetsTheStateItIsGiven(t *testing.T) {
	t.Parallel()
	h := apitest.AsBob(t)
	path := apitest.WorkflowsPath + "/" + create(t, h).Id.String()
	// The same state twice gives the same answer, and an empty body changes
	// nothing.
	for _, c := range []struct {
		body string
		want bool
	}{{`{"enabled":true}`, true}, {`{"enabled":true}`, true}, {`{}`, true}, {`{"enabled":false}`, false}} {
		rec := apitest.Send(t, h, http.MethodPatch, path, c.body, nil)
		if got := apitest.Decode[api.Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || got.Enabled != c.want {
			t.Errorf("PATCH %s: status = %d, enabled %v; want %v", c.body, rec.Code, got.Enabled, c.want)
		}
	}
}

func TestDeleteTwiceSucceedsAndTheWorkflowIsGone(t *testing.T) {
	t.Parallel()
	h := apitest.AsBob(t)
	path := apitest.WorkflowsPath + "/" + create(t, h).Id.String()
	for range 2 {
		if rec := apitest.Send(t, h, http.MethodDelete, path, "", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE: status = %d; body %s", rec.Code, rec.Body)
		}
	}
	if rec := apitest.Send(t, h, http.MethodGet, path, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET after DELETE: status = %d, want 404", rec.Code)
	}
}

// workflow is a valid workflow whose only reaction is of service, a service
// of nodetest.OAuth2Registry.
func workflow(name, service string) string {
	return fmt.Sprintf(`{"name":%q,"definition":{"trigger":{"id":"trigger","type":"fake.opened"},`+
		`"reactions":[{"id":"node_1","type":"%s.send","params":{"to":"x"}}]}}`, name, service)
}

// blocks reads the services that block each workflow of h's user, as
// "service: reason", by name of the workflow.
func blocks(t *testing.T, h http.Handler) map[string]string {
	t.Helper()
	rec := apitest.Send(t, h, http.MethodGet, apitest.WorkflowsPath, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: status = %d; body %s", rec.Code, rec.Body)
	}
	got := map[string]string{}
	for _, w := range apitest.Decode[api.WorkflowPage](t, rec.Body.String()).Items {
		var list []string
		for _, b := range w.BlockedBy {
			list = append(list, b.Service+": "+string(b.Reason))
		}
		got[w.Name] = strings.Join(list, ", ")
	}
	return got
}

func TestADisconnectedServiceBlocksEveryWorkflowThatUsesIt(t *testing.T) {
	t.Parallel()
	s := apitest.ServeWorkflows(t, server.Server{Nodes: nodetest.OAuth2Registry(t)})
	bob := s.As("bob")
	s.As("eve")
	s.Connect("eve", "secure") // another user's connections do not count
	s.Connect("bob", "secure")
	s.Connect("bob", "vault")
	for name, service := range map[string]string{"one": "secure", "two": "secure", "other": "vault", "free": "fake"} {
		if rec := apitest.Send(t, bob, http.MethodPost, apitest.WorkflowsPath, workflow(name, service), nil); rec.Code != http.StatusCreated {
			t.Fatalf("create %s: status = %d; body %s", name, rec.Code, rec.Body)
		}
	}
	check := func(when string, want map[string]string) {
		t.Helper()
		if got := blocks(t, bob); !maps.Equal(got, want) {
			t.Errorf("%s, the workflows are blocked by %v, want %v", when, got, want)
		}
	}
	running := map[string]string{"one": "", "two": "", "other": "", "free": ""}

	check("with every service connected", running)
	if rec := apitest.Send(t, bob, http.MethodDelete, apitest.ConnectionsPath+"/secure", "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("disconnect: status = %d; body %s", rec.Code, rec.Body)
	}
	const missing = "secure: connection.missing"
	check("once secure is disconnected", map[string]string{"one": missing, "two": missing, "other": "", "free": ""})
	s.Break("bob", "provider.refused") // only vault is left
	check("once vault is broken", map[string]string{"one": missing, "two": missing, "other": "vault: connection.broken", "free": ""})
	s.Exec("UPDATE connections SET broken_reason = NULL")
	s.Connect("bob", "secure")
	check("once both are connected again", running)
}

// Each route that answers a workflow says what blocks it, and changes nothing
// of whether it is enabled.
func TestEveryRouteShowsWhatBlocksAWorkflow(t *testing.T) {
	t.Parallel()
	bob := apitest.ServeWorkflows(t, server.Server{Nodes: nodetest.OAuth2Registry(t)}).As("bob")
	rec := apitest.Send(t, bob, http.MethodPost, apitest.WorkflowsPath, workflow("w", "secure"), nil)
	path := apitest.WorkflowsPath + "/" + apitest.Decode[api.Workflow](t, rec.Body.String()).Id.String()
	check := func(route string, body string, enabled bool) {
		t.Helper()
		w := apitest.Decode[api.Workflow](t, body)
		if len(w.BlockedBy) != 1 || w.BlockedBy[0].Service != "secure" || w.BlockedBy[0].Reason != "connection.missing" || w.Enabled != enabled {
			t.Errorf("%s answers %s; want blocked by secure, enabled %v", route, body, enabled)
		}
	}
	check("POST", rec.Body.String(), false)
	for _, c := range []struct {
		method, body string
		enabled      bool
	}{
		{http.MethodGet, "", false},
		{http.MethodPut, workflow("w", "secure"), false},
		{http.MethodPatch, `{"enabled":true}`, true},
		{http.MethodPatch, `{}`, true},
	} {
		check(c.method+" "+c.body, apitest.Send(t, bob, c.method, path, c.body, nil).Body.String(), c.enabled)
	}
}

func TestAWorkflowNothingBlocksAnswersAnEmptyArray(t *testing.T) {
	t.Parallel()
	rec := apitest.CreateWorkflow(t, apitest.AsBob(t))
	if !strings.Contains(rec.Body.String(), `"blockedBy":[]`) {
		t.Errorf("body %s, want \"blockedBy\":[]", rec.Body)
	}
}

func TestEveryRouteShowsTheNewestRunOfAWorkflow(t *testing.T) {
	t.Parallel()
	s := apitest.NewWorkflowsServer(t)
	bob := s.BobWithARun()
	path := apitest.WorkflowsPath + "/" + apitest.StoredWorkflowID
	never := create(t, bob) // a workflow that never ran shows no lastRun
	if never.LastRun != nil {
		t.Errorf("POST answers lastRun %+v, want none", *never.LastRun)
	}

	check := func(route string, w api.Workflow, status api.RunStatus) {
		t.Helper()
		if w.LastRun == nil || w.LastRun.Id.String() != apitest.StoredRunID || w.LastRun.Status != status || w.LastRun.CreatedAt.IsZero() {
			t.Errorf("%s answers lastRun %+v, want the run %s, %s", route, w.LastRun, apitest.StoredRunID, status)
		}
	}
	routes := func(status api.RunStatus) {
		t.Helper()
		page := apitest.Decode[api.WorkflowPage](t, apitest.Send(t, bob, http.MethodGet, apitest.WorkflowsPath, "", nil).Body.String())
		for _, w := range page.Items {
			if w.Id != never.Id {
				check("GET list", w, status)
			} else if w.LastRun != nil {
				t.Errorf("GET list: lastRun of the workflow that never ran = %+v, want none", *w.LastRun)
			}
		}
		for _, c := range []struct{ method, body string }{
			{http.MethodGet, ""},
			{http.MethodPut, apitest.ValidWorkflow},
			{http.MethodPatch, `{"enabled":true}`},
		} {
			check(c.method, apitest.Decode[api.Workflow](t, apitest.Send(t, bob, c.method, path, c.body, nil).Body.String()), status)
		}
	}
	routes(api.Queued)
	s.FinishRun(engine.Result{Status: engine.StatusFailed})
	routes(api.Failed)
}

// A client that gets a 500 sends its request again: nothing must have been
// saved.
func TestAFailureToReadTheConnectionsSavesNothing(t *testing.T) {
	t.Parallel()
	s := apitest.NewWorkflowsServer(t)
	bob := s.As("bob")
	path := apitest.WorkflowsPath + "/" + create(t, bob).Id.String()
	s.Exec("ALTER TABLE connections RENAME TO hidden")
	replaced := strings.Replace(apitest.ValidWorkflow, "Mail me", "Replaced", 1)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, apitest.WorkflowsPath, replaced},
		{http.MethodPut, path, replaced},
		{http.MethodPatch, path, `{"enabled":true}`},
	} {
		if rec := apitest.Send(t, bob, c.method, c.path, c.body, nil); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status = %d, want 500; body %s", c.method, rec.Code, rec.Body)
		}
	}
	s.Exec("ALTER TABLE hidden RENAME TO connections")
	rec := apitest.Send(t, bob, http.MethodGet, apitest.WorkflowsPath, "", nil)
	page := apitest.Decode[api.WorkflowPage](t, rec.Body.String())
	if page.Total != 1 || page.Items[0].Name != "Mail me" || page.Items[0].Enabled {
		t.Errorf("after the failures the workflows are %+v; want Mail me only, disabled", page)
	}
}
