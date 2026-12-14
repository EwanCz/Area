package workflows_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes/workflows"
	"github.com/EwanCz/Area/back/internal/api"
)

func enabled(t *testing.T, h http.Handler, path string) bool {
	t.Helper()
	return apitest.Decode[api.Workflow](t, apitest.Send(t, h, http.MethodGet, path, "", nil).Body.String()).Enabled
}

func TestEnablingRecordsWhatTheTriggerWatchesAndDisablingRemovesIt(t *testing.T) {
	t.Parallel()
	s, calls := apitest.ServeWatching(t)
	bob, eve := s.As("bob"), s.As("eve")
	s.Connect("bob", "secure")
	s.Connect("eve", "secure")
	path := apitest.CreateWatched(t, bob, "mine", "repo-7")
	apitest.CreateWatched(t, eve, "theirs", "repo-7") // two workflows on one resource: two rows
	if s.Watches() != nil {
		t.Fatalf("before enabling, watches = %v, want none", s.Watches())
	}

	rec := apitest.Send(t, bob, http.MethodPatch, path, `{"enabled":true}`, nil)
	if got := apitest.Decode[api.Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || !got.Enabled {
		t.Fatalf("enable: status = %d, %s", rec.Code, rec.Body)
	}
	eves := apitest.Decode[api.WorkflowPage](t, apitest.Send(t, eve, http.MethodGet, apitest.WorkflowsPath, "", nil).Body.String()).Items[0]
	apitest.Send(t, eve, http.MethodPatch, apitest.WorkflowsPath+"/"+eves.Id.String(), `{"enabled":true}`, nil)
	if want := []string{"mine: secure inst 7", "theirs: secure inst 7"}; !slices.Equal(s.Watches(), want) {
		t.Errorf("watches = %v, want %v", s.Watches(), want)
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("the service called %d times, want 2", n)
	}

	// Disabling needs no connection: a broken one can still be turned off.
	s.Break("bob", "provider.refused")
	rec = apitest.Send(t, bob, http.MethodPatch, path, `{"enabled":false}`, nil)
	if got := apitest.Decode[api.Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || got.Enabled {
		t.Fatalf("disable: status = %d, %s", rec.Code, rec.Body)
	}
	if want := []string{"theirs: secure inst 7"}; !slices.Equal(s.Watches(), want) {
		t.Errorf("after disabling, watches = %v, want %v", s.Watches(), want)
	}
	// Deleting an enabled workflow deletes what it watched.
	apitest.Send(t, eve, http.MethodDelete, apitest.WorkflowsPath+"/"+eves.Id.String(), "", nil)
	if s.Watches() != nil {
		t.Errorf("after deleting, watches = %v, want none", s.Watches())
	}
}

// Each refusal leaves the workflow disabled and records nothing.
func TestEnablingIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	workflows.SetWatchBudget(t, 100*time.Millisecond)
	cases := map[string]struct {
		source    string
		connect   func(*apitest.WorkflowsServer)
		status    int
		code      string
		calls     int32
		fieldStep string
	}{
		"not connected":     {"repo-7", func(*apitest.WorkflowsServer) {}, http.StatusConflict, "connection.required", 0, ""},
		"connection broken": {"repo-7", func(s *apitest.WorkflowsServer) { s.Connect("bob", "secure"); s.Break("bob", "x") }, http.StatusConflict, "connection.required", 0, ""},
		"may not watch":     {"hidden", func(s *apitest.WorkflowsServer) { s.Connect("bob", "secure") }, http.StatusUnprocessableEntity, "workflow.source_unreachable", 1, "trigger/source"},
		"service fails":     {"down", func(s *apitest.WorkflowsServer) { s.Connect("bob", "secure") }, http.StatusBadGateway, "service.unavailable", 1, ""},
		"service too slow":  {"slow", func(s *apitest.WorkflowsServer) { s.Connect("bob", "secure") }, http.StatusBadGateway, "service.unavailable", 1, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s, calls := apitest.ServeWatching(t)
			bob := s.As("bob")
			c.connect(s)
			path := apitest.CreateWatched(t, bob, "mine", c.source)
			start := time.Now()
			rec := apitest.Send(t, bob, http.MethodPatch, path, `{"enabled":true}`, nil)
			p := apitest.DecodeProblem(t, rec, c.status)
			if p.Code != c.code {
				t.Errorf("code = %s, want %s", p.Code, c.code)
			}
			if c.fieldStep != "" && (len(p.Errors) != 1 || p.Errors[0].Step+"/"+p.Errors[0].Field != c.fieldStep) {
				t.Errorf("errors = %+v, want one on %s", p.Errors, c.fieldStep)
			}
			if elapsed := time.Since(start); elapsed > 5*time.Second {
				t.Errorf("answered after %s, want within the budget", elapsed)
			}
			if n := calls.Load(); n != c.calls {
				t.Errorf("the service called %d times, want %d", n, c.calls)
			}
			if enabled(t, bob, path) || s.Watches() != nil {
				t.Errorf("after the refusal: enabled %v, watches %v; want disabled, none", enabled(t, bob, path), s.Watches())
			}
		})
	}
}

func TestAnotherUserCannotEnableAWorkflowNorMakeItCheck(t *testing.T) {
	t.Parallel()
	s, calls := apitest.ServeWatching(t)
	bob, eve := s.As("bob"), s.As("eve")
	s.Connect("eve", "secure")
	path := apitest.CreateWatched(t, bob, "mine", "repo-7")
	rec := apitest.Send(t, eve, http.MethodPatch, path, `{"enabled":true}`, nil)
	if p := apitest.DecodeProblem(t, rec, http.StatusNotFound); p.Code != "workflow.not_found" {
		t.Errorf("code = %s, want workflow.not_found", p.Code)
	}
	if n := calls.Load(); n != 0 || s.Watches() != nil {
		t.Errorf("the service called %d times, watches %v; want none", n, s.Watches())
	}
}

func TestATriggerThatWatchesNothingRecordsNothing(t *testing.T) {
	t.Parallel()
	s := apitest.NewWorkflowsServer(t)
	bob := s.As("bob")
	path := apitest.WorkflowsPath + "/" + create(t, bob).Id.String()
	if rec := apitest.Send(t, bob, http.MethodPatch, path, `{"enabled":true}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	if s.Watches() != nil {
		t.Errorf("watches = %v, want none", s.Watches())
	}
}

// A PUT on an enabled workflow checks its new trigger and records what it
// watches in the same request; a refusal changes nothing.
func TestReplacingAnEnabledWorkflowRebindsIt(t *testing.T) {
	t.Parallel()
	s, calls := apitest.ServeWatching(t)
	bob := s.As("bob")
	s.Connect("bob", "secure")
	path := apitest.CreateWatched(t, bob, "mine", "repo-7")
	apitest.Send(t, bob, http.MethodPatch, path, `{"enabled":true}`, nil)

	rec := apitest.Send(t, bob, http.MethodPut, path, apitest.WatchedWorkflow("mine", "repo-8"), nil)
	if got := apitest.Decode[api.Workflow](t, rec.Body.String()); rec.Code != http.StatusOK || !got.Enabled {
		t.Fatalf("PUT: status = %d, %s", rec.Code, rec.Body)
	}
	if want := []string{"mine: secure inst 8"}; !slices.Equal(s.Watches(), want) {
		t.Errorf("after PUT, watches = %v, want %v", s.Watches(), want)
	}

	rec = apitest.Send(t, bob, http.MethodPut, path, apitest.WatchedWorkflow("renamed", "hidden"), nil)
	if p := apitest.DecodeProblem(t, rec, http.StatusUnprocessableEntity); p.Code != "workflow.source_unreachable" {
		t.Errorf("PUT of a hidden source: code = %s, want workflow.source_unreachable", p.Code)
	}
	got := apitest.Decode[api.Workflow](t, apitest.Send(t, bob, http.MethodGet, path, "", nil).Body.String())
	if want := []string{"mine: secure inst 8"}; got.Name != "mine" || !got.Enabled || !slices.Equal(s.Watches(), want) {
		t.Errorf("after the refused PUT: %s, enabled %v, watches %v; want mine, enabled, %v", got.Name, got.Enabled, s.Watches(), want)
	}

	// A disabled workflow is not checked when replaced.
	apitest.Send(t, bob, http.MethodPatch, path, `{"enabled":false}`, nil)
	before := calls.Load()
	if rec := apitest.Send(t, bob, http.MethodPut, path, apitest.WatchedWorkflow("mine", "hidden"), nil); rec.Code != http.StatusOK {
		t.Errorf("PUT of a disabled workflow: status = %d; body %s", rec.Code, rec.Body)
	}
	if calls.Load() != before || s.Watches() != nil {
		t.Errorf("PUT of a disabled workflow called Watch %d times, watches %v; want none", calls.Load()-before, s.Watches())
	}
}
