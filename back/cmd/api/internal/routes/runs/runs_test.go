package runs_test

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node"
)

const (
	workflowRunsPath = apitest.WorkflowsPath + "/" + apitest.StoredWorkflowID + "/runs"
	runPath          = "/api/runs/" + apitest.StoredRunID
)

// wantRun is the run of apitest.BobWithARun as back/openapi.yaml shows it: a
// queued run has no error, no start nor end time, and no step yet.
var wantRun = map[string]any{
	"id":          apitest.StoredRunID,
	"workflowId":  apitest.StoredWorkflowID,
	"status":      "queued",
	"triggerData": apitest.RunTriggerData,
	"steps":       []any{},
}

// withoutCreatedAt decodes a run and checks then drops its creation time,
// which the database sets.
func withoutCreatedAt(t *testing.T, run map[string]any) map[string]any {
	t.Helper()
	wantDateTime(t, run, "createdAt")
	delete(run, "createdAt")
	return run
}

// wantDateTime checks that the member key of run is a date-time.
func wantDateTime(t *testing.T, run map[string]any, key string) {
	t.Helper()
	if s, _ := run[key].(string); s == "" {
		t.Errorf("%s = %v, want a date-time", key, run[key])
	}
}

func TestGetRunShowsTheRunOfTheUser(t *testing.T) {
	t.Parallel()
	rec := apitest.Send(t, apitest.BobWithARun(t), http.MethodGet, runPath, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	run := apitest.Decode[map[string]any](t, rec.Body.String())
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
	page := apitest.Decode[struct {
		Items []map[string]any
		Total int
	}](t, rec.Body.String())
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

func TestAnEndedRunShowsTheStepsItExecuted(t *testing.T) {
	t.Parallel()
	wantTrigger := map[string]any{"id": "trigger", "type": "fake.opened", "status": "succeeded", "keys": map[string]any{"author": "octocat"}}
	wantSent := map[string]any{"id": "node_1", "type": "fake.send", "status": "succeeded", "params": map[string]any{"to": "octocat"}, "keys": map[string]any{"id": "42"}}
	succeeded := engine.Result{Status: engine.StatusSucceeded, Steps: apitest.FailedRun.Steps[:2]}
	// The same run, its second node failing with a code clients translate.
	coded := apitest.FailedRun
	coded.Steps = slices.Clone(coded.Steps)
	coded.Steps[2].Err = node.Fail("discord.rate_limited", errors.New("boom"))
	cases := []struct {
		name      string
		result    engine.Result
		wantError any
		wantSteps []any
	}{
		{name: "succeeded", result: succeeded, wantSteps: []any{wantTrigger, wantSent}},
		{
			name:      "failed at its second node",
			result:    apitest.FailedRun,
			wantError: `step "node_2": boom`,
			wantSteps: []any{wantTrigger, wantSent, map[string]any{
				"id": "node_2", "type": "fake.send", "status": "failed", "params": map[string]any{"to": "eve"}, "error": "boom",
			}},
		},
		{
			name:      "failed with a code",
			result:    coded,
			wantError: `step "node_2": boom`,
			wantSteps: []any{wantTrigger, wantSent, map[string]any{
				"id": "node_2", "type": "fake.send", "status": "failed", "params": map[string]any{"to": "eve"}, "error": "boom",
				"errorCode": "discord.rate_limited",
			}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := apitest.NewWorkflowsServer(t)
			bob := s.BobWithARun()
			s.FinishRun(c.result)

			list := apitest.Decode[struct{ Items []map[string]any }](t, apitest.Send(t, bob, http.MethodGet, workflowRunsPath, "", nil).Body.String())
			one := apitest.Decode[map[string]any](t, apitest.Send(t, bob, http.MethodGet, runPath, "", nil).Body.String())
			for route, run := range map[string]map[string]any{"list": list.Items[0], "run": one} {
				if !reflect.DeepEqual(run["steps"], c.wantSteps) {
					t.Errorf("%s: steps = %v, want %v", route, run["steps"], c.wantSteps)
				}
				if run["error"] != c.wantError {
					t.Errorf("%s: error = %v, want %v", route, run["error"], c.wantError)
				}
				wantDateTime(t, run, "startedAt")
				wantDateTime(t, run, "finishedAt")
			}
		})
	}
}
