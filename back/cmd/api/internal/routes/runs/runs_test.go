package runs_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
)

const (
	workflowRunsPath = apitest.WorkflowsPath + "/" + apitest.StoredWorkflowID + "/runs"
	runPath          = "/api/runs/" + apitest.StoredRunID
)

// wantRun is the run of apitest.BobWithARun as back/openapi.yaml shows it: a
// queued run has no error member.
var wantRun = map[string]any{
	"id":          apitest.StoredRunID,
	"workflowId":  apitest.StoredWorkflowID,
	"status":      "queued",
	"triggerData": apitest.RunTriggerData,
}

// withoutCreatedAt decodes a run and checks then drops its creation time,
// which the database sets.
func withoutCreatedAt(t *testing.T, run map[string]any) map[string]any {
	t.Helper()
	if s, _ := run["createdAt"].(string); s == "" {
		t.Errorf("createdAt = %v, want a date-time", run["createdAt"])
	}
	delete(run, "createdAt")
	return run
}

func decode(t *testing.T, body []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(body, v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
}

func TestGetRunShowsTheRunOfTheUser(t *testing.T) {
	t.Parallel()
	rec := apitest.Send(t, apitest.BobWithARun(t), http.MethodGet, runPath, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	var run map[string]any
	decode(t, rec.Body.Bytes(), &run)
	if got := withoutCreatedAt(t, run); !reflect.DeepEqual(got, wantRun) {
		t.Errorf("run = %v, want %v", got, wantRun)
	}
}

func TestListWorkflowRunsShowsItsRuns(t *testing.T) {
	t.Parallel()
	rec := apitest.Send(t, apitest.BobWithARun(t), http.MethodGet, workflowRunsPath, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	var page struct {
		Items []map[string]any
		Total int
	}
	decode(t, rec.Body.Bytes(), &page)
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("page = %+v, want the one run", page)
	}
	if got := withoutCreatedAt(t, page.Items[0]); !reflect.DeepEqual(got, wantRun) {
		t.Errorf("run = %v, want %v", got, wantRun)
	}
}

func TestListWorkflowRunsOfAWorkflowThatNeverRanIsEmpty(t *testing.T) {
	t.Parallel()
	rec := apitest.Send(t, apitest.BobWithAWorkflow(t), http.MethodGet, workflowRunsPath, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	// An empty list, never null: a client iterates over items without a check.
	if got, want := rec.Body.String(), `{"items":[],"total":0}`+"\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestAnotherUserSeesNeitherTheRunNorTheRunsOfTheWorkflow(t *testing.T) {
	t.Parallel()
	s := apitest.NewWorkflowsServer(t)
	s.BobWithARun()
	eve := s.As("eve")

	for _, c := range []struct{ path, code string }{
		{runPath, "run.not_found"},
		{workflowRunsPath, "workflow.not_found"},
	} {
		p := apitest.DecodeProblem(t, apitest.Send(t, eve, http.MethodGet, c.path, "", nil), http.StatusNotFound)
		if p.Code != c.code {
			t.Errorf("GET %s by eve: code = %s, want %s", c.path, p.Code, c.code)
		}
	}
}

func TestListWorkflowRunsRefusesAPageOutOfItsBounds(t *testing.T) {
	t.Parallel()
	h := apitest.BobWithAWorkflow(t)
	for _, query := range []string{"?limit=0", "?limit=101", "?offset=-1"} {
		p := apitest.DecodeProblem(t, apitest.Send(t, h, http.MethodGet, workflowRunsPath+query, "", nil), http.StatusBadRequest)
		if p.Code != "request.invalid_parameter" {
			t.Errorf("%s: code = %s, want request.invalid_parameter", query, p.Code)
		}
	}
	for _, query := range []string{"?limit=1", "?limit=100"} {
		if rec := apitest.Send(t, h, http.MethodGet, workflowRunsPath+query, "", nil); rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200; body %s", query, rec.Code, rec.Body)
		}
	}
}
