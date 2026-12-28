// Package runs shows the runs of the workflows of the session's user.
package runs

import (
	"context"
	"errors"
	"net/http"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	workflowroutes "github.com/EwanCz/Area/back/cmd/api/internal/routes/workflows"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// Handler implements the operations on runs.
type Handler struct {
	Runs      *runs.Store
	Workflows *workflows.Store
}

// ListWorkflowRuns answers 404 for a workflow the caller does not have, so an
// empty page always means a workflow of theirs that never ran.
func (h Handler) ListWorkflowRuns(ctx context.Context, req api.ListWorkflowRunsRequestObject) (api.ListWorkflowRunsResponseObject, error) {
	limit, offset, err := routes.Page(req.Params.Limit, req.Params.Offset)
	if err != nil {
		return nil, err
	}
	caller := session.Caller(ctx).ID
	if _, err := h.Workflows.Get(ctx, caller, req.Id); err != nil {
		return nil, workflowroutes.Error(err, req.Id)
	}
	list, total, err := h.Runs.List(ctx, caller, req.Id, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]api.Run, len(list))
	for i, r := range list {
		items[i] = runBody(r)
	}
	return api.ListWorkflowRuns200JSONResponse{Items: items, Total: int(total)}, nil
}

func (h Handler) GetRun(ctx context.Context, req api.GetRunRequestObject) (api.GetRunResponseObject, error) {
	r, err := h.Runs.Get(ctx, session.Caller(ctx).ID, req.Id)
	if errors.Is(err, runs.ErrNotFound) {
		return nil, problem.New(http.StatusNotFound, api.CodeRunNotFound, "You have no run "+req.Id.String()+".")
	}
	if err != nil {
		return nil, err
	}
	return api.GetRun200JSONResponse(runBody(r)), nil
}

// runBody is r as the API shows it: without the id of its user, who is always
// the caller, nor its event, which clients never read.
func runBody(r runs.Run) api.Run {
	steps := make([]api.RunStep, len(r.Steps)) // sent as [], not null
	for i, st := range r.Steps {
		steps[i] = api.RunStep{
			Id: st.ID, Type: st.Type, Status: api.RunStepStatus(st.Status),
			Params: (*map[string]any)(st.Params), Keys: (*map[string]any)(st.Keys), Error: st.Error, ErrorCode: st.ErrorCode,
		}
	}
	return api.Run{
		Id: r.ID, WorkflowId: r.WorkflowID, Status: api.RunStatus(r.Status),
		TriggerData: r.TriggerData, Steps: steps, Error: r.Error,
		CreatedAt: r.CreatedAt, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
	}
}
