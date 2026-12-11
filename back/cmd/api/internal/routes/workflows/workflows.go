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
	"github.com/EwanCz/Area/back/internal/connections"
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
	Store       *workflows.Store
	Nodes       *node.Registry // the node types a workflow may use
	Connections *connections.Store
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
	connected, err := h.connected(ctx)
	if err != nil {
		return nil, err
	}
	list, total, err := h.Store.List(ctx, session.Caller(ctx).ID, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]api.Workflow, len(list))
	for i, w := range list {
		items[i] = h.workflowBody(w, connected)
	}
	return api.ListWorkflows200JSONResponse{Items: items, Total: int(total)}, nil
}

func (h Handler) CreateWorkflow(ctx context.Context, req api.CreateWorkflowRequestObject) (api.CreateWorkflowResponseObject, error) {
	if err := h.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	connected, err := h.connected(ctx)
	if err != nil {
		return nil, err
	}
	w := workflows.Workflow{UserID: session.Caller(ctx).ID, Name: req.Body.Name, Definition: req.Body.Definition}
	if err := h.Store.Create(ctx, &w); err != nil {
		return nil, err
	}
	return api.CreateWorkflow201JSONResponse{
		Body:    h.workflowBody(w, connected),
		Headers: api.CreateWorkflow201ResponseHeaders{Location: workflowsPath + w.ID.String()},
	}, nil
}

func (h Handler) GetWorkflow(ctx context.Context, req api.GetWorkflowRequestObject) (api.GetWorkflowResponseObject, error) {
	connected, err := h.connected(ctx)
	if err != nil {
		return nil, err
	}
	w, err := h.Store.Get(ctx, session.Caller(ctx).ID, req.Id)
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return api.GetWorkflow200JSONResponse(h.workflowBody(w, connected)), nil
}

func (h Handler) ReplaceWorkflow(ctx context.Context, req api.ReplaceWorkflowRequestObject) (api.ReplaceWorkflowResponseObject, error) {
	if err := h.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	connected, err := h.connected(ctx)
	if err != nil {
		return nil, err
	}
	w, err := h.Store.Replace(ctx, session.Caller(ctx).ID, req.Id, req.Body.Name, req.Body.Definition)
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return api.ReplaceWorkflow200JSONResponse(h.workflowBody(w, connected)), nil
}

// UpdateWorkflow changes the members the body holds, today only enabled.
func (h Handler) UpdateWorkflow(ctx context.Context, req api.UpdateWorkflowRequestObject) (api.UpdateWorkflowResponseObject, error) {
	connected, err := h.connected(ctx)
	if err != nil {
		return nil, err
	}
	var w workflows.Workflow
	if req.Body.Enabled != nil {
		w, err = h.Store.SetEnabled(ctx, session.Caller(ctx).ID, req.Id, *req.Body.Enabled)
	} else {
		w, err = h.Store.Get(ctx, session.Caller(ctx).ID, req.Id)
	}
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return api.UpdateWorkflow200JSONResponse(h.workflowBody(w, connected)), nil
}

func (h Handler) DeleteWorkflow(ctx context.Context, req api.DeleteWorkflowRequestObject) (api.DeleteWorkflowResponseObject, error) {
	if err := h.Store.Delete(ctx, session.Caller(ctx).ID, req.Id); err != nil {
		return nil, err
	}
	return api.DeleteWorkflow204Response{}, nil
}

// checkWorkflow answers 422 with the rules the workflow breaks, before the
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

// connected returns the connections of the caller, which workflowBody needs.
// It is called before a write: a failure after it would answer 500 for a
// workflow that was saved, and the client would send it again.
func (h Handler) connected(ctx context.Context) ([]connections.Connection, error) {
	return h.Connections.List(ctx, session.Caller(ctx).ID)
}

// workflowBody is w as the API shows it to its user, who has the connections
// connected: without the id of that user, who is always the caller.
func (h Handler) workflowBody(w workflows.Workflow, connected []connections.Connection) api.Workflow {
	blockedBy := []api.WorkflowBlock{} // sent as [], not null
	for _, b := range connections.Blocks(connected, w.Definition.OAuth2Services(h.Nodes)) {
		blockedBy = append(blockedBy, api.WorkflowBlock{Service: b.Service, Reason: api.WorkflowBlockReason(b.Reason)})
	}
	return api.Workflow{
		Id: w.ID, Name: w.Name, Enabled: w.Enabled, BlockedBy: blockedBy, Definition: w.Definition,
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
}
