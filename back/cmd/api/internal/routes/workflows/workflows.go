// Package workflows lists, creates, changes and deletes the workflows of the
// session's user.
package workflows

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// workflowsPath prefixes the path of one workflow, as its Location header
// gives it.
const workflowsPath = routes.BasePath + "/workflows/"

// The page of GET /workflows: defaultPageSize when the client sets no limit,
// at most maxPageSize, as back/openapi.yaml documents.
const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// Handler implements the operations on workflows.
type Handler struct {
	Store *workflows.Store
	Nodes *node.Registry // the node types a workflow may use
}

func (h Handler) ListWorkflows(ctx context.Context, req api.ListWorkflowsRequestObject) (api.ListWorkflowsResponseObject, error) {
	limit, offset := defaultPageSize, 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	// The generated code checks the type of a parameter, not its range.
	if limit < 1 || limit > maxPageSize || offset < 0 {
		return nil, problem.New(http.StatusBadRequest, api.CodeRequestInvalidParameter,
			fmt.Sprintf("limit is 1 to %d, and offset 0 or more.", maxPageSize))
	}
	list, total, err := h.Store.List(ctx, session.Caller(ctx).ID, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]api.Workflow, len(list))
	for i, w := range list {
		items[i] = workflowBody(w)
	}
	return api.ListWorkflows200JSONResponse{Items: items, Total: int(total)}, nil
}

func (h Handler) CreateWorkflow(ctx context.Context, req api.CreateWorkflowRequestObject) (api.CreateWorkflowResponseObject, error) {
	if err := h.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	w := workflows.Workflow{UserID: session.Caller(ctx).ID, Name: req.Body.Name, Definition: req.Body.Definition}
	if err := h.Store.Create(ctx, &w); err != nil {
		return nil, err
	}
	return api.CreateWorkflow201JSONResponse{
		Body:    workflowBody(w),
		Headers: api.CreateWorkflow201ResponseHeaders{Location: workflowsPath + w.ID.String()},
	}, nil
}

func (h Handler) GetWorkflow(ctx context.Context, req api.GetWorkflowRequestObject) (api.GetWorkflowResponseObject, error) {
	w, err := h.Store.Get(ctx, session.Caller(ctx).ID, req.Id)
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return api.GetWorkflow200JSONResponse(workflowBody(w)), nil
}

func (h Handler) ReplaceWorkflow(ctx context.Context, req api.ReplaceWorkflowRequestObject) (api.ReplaceWorkflowResponseObject, error) {
	if err := h.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	w, err := h.Store.Replace(ctx, session.Caller(ctx).ID, req.Id, req.Body.Name, req.Body.Definition)
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return api.ReplaceWorkflow200JSONResponse(workflowBody(w)), nil
}

// UpdateWorkflow changes the members the body holds, today only enabled.
func (h Handler) UpdateWorkflow(ctx context.Context, req api.UpdateWorkflowRequestObject) (api.UpdateWorkflowResponseObject, error) {
	var (
		w   workflows.Workflow
		err error
	)
	if req.Body.Enabled != nil {
		w, err = h.Store.SetEnabled(ctx, session.Caller(ctx).ID, req.Id, *req.Body.Enabled)
	} else {
		w, err = h.Store.Get(ctx, session.Caller(ctx).ID, req.Id)
	}
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return api.UpdateWorkflow200JSONResponse(workflowBody(w)), nil
}

func (h Handler) DeleteWorkflow(ctx context.Context, req api.DeleteWorkflowRequestObject) (api.DeleteWorkflowResponseObject, error) {
	if err := h.Store.Delete(ctx, session.Caller(ctx).ID, req.Id); err != nil {
		return nil, err
	}
	return api.DeleteWorkflow204Response{}, nil
}

// checkWorkflow answers 422 with every rule the workflow breaks, before the
// store is called.
func (h Handler) checkWorkflow(name string, d workflows.Definition) error {
	problems := append(workflows.ValidateName(name), workflows.Validate(d, h.Nodes)...)
	if len(problems) == 0 {
		return nil
	}
	fields := make([]api.ProblemField, len(problems))
	for i, p := range problems {
		fields[i] = api.ProblemField{Detail: p.Message}
		if p.Step != "" {
			fields[i].Step = new(p.Step)
		}
		if p.Param != "" {
			fields[i].Field = new(p.Param)
		}
	}
	return problem.New(http.StatusUnprocessableEntity, api.CodeWorkflowInvalid, "The workflow breaks a rule.", fields...)
}

// workflowError turns workflows.ErrNotFound into its 404, and leaves any
// other error to answer 500.
func workflowError(err error, id uuid.UUID) error {
	if errors.Is(err, workflows.ErrNotFound) {
		return problem.New(http.StatusNotFound, api.CodeWorkflowNotFound, "You have no workflow "+id.String()+".")
	}
	return err
}

// workflowBody is w as the API shows it: without the id of its user, who is
// always the caller.
func workflowBody(w workflows.Workflow) api.Workflow {
	return api.Workflow{
		Id: w.ID, Name: w.Name, Enabled: w.Enabled, Definition: w.Definition,
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
}
