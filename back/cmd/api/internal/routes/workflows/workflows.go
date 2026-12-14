// Package workflows lists, creates, changes and deletes the workflows of the
// session's user.
package workflows

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// workflowsPath prefixes the path of one workflow, as its Location header
// gives it.
const workflowsPath = routes.BasePath + "/workflows/"

// Handler implements the operations on workflows.
type Handler struct {
	Store       *workflows.Store
	Nodes       *node.Registry // the node types a workflow may use
	Connections *connections.Store
	Runs        *runs.Store // the newest run each workflow shows
}

func (h Handler) ListWorkflows(ctx context.Context, req api.ListWorkflowsRequestObject) (api.ListWorkflowsResponseObject, error) {
	limit, offset, err := routes.Page(req.Params.Limit, req.Params.Offset)
	if err != nil {
		return nil, err
	}
	list, total, err := h.Store.List(ctx, session.Caller(ctx).ID, limit, offset)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(list))
	for i, w := range list {
		ids[i] = w.ID
	}
	v, err := h.view(ctx, ids...)
	if err != nil {
		return nil, err
	}
	items := make([]api.Workflow, len(list))
	for i, w := range list {
		items[i] = v.body(w)
	}
	return api.ListWorkflows200JSONResponse{Items: items, Total: int(total)}, nil
}

func (h Handler) CreateWorkflow(ctx context.Context, req api.CreateWorkflowRequestObject) (api.CreateWorkflowResponseObject, error) {
	if err := h.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	v, err := h.view(ctx) // a new workflow never ran
	if err != nil {
		return nil, err
	}
	w := workflows.Workflow{UserID: session.Caller(ctx).ID, Name: req.Body.Name, Definition: req.Body.Definition}
	if err := h.Store.Create(ctx, &w); err != nil {
		return nil, err
	}
	return api.CreateWorkflow201JSONResponse{
		Body:    v.body(w),
		Headers: api.CreateWorkflow201ResponseHeaders{Location: workflowsPath + w.ID.String()},
	}, nil
}

func (h Handler) GetWorkflow(ctx context.Context, req api.GetWorkflowRequestObject) (api.GetWorkflowResponseObject, error) {
	w, err := h.Store.Get(ctx, session.Caller(ctx).ID, req.Id)
	if err != nil {
		return nil, Error(err, req.Id)
	}
	v, err := h.view(ctx, w.ID)
	if err != nil {
		return nil, err
	}
	return api.GetWorkflow200JSONResponse(v.body(w)), nil
}

func (h Handler) ReplaceWorkflow(ctx context.Context, req api.ReplaceWorkflowRequestObject) (api.ReplaceWorkflowResponseObject, error) {
	if err := h.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	v, err := h.view(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	w, err := h.Store.Replace(ctx, session.Caller(ctx).ID, req.Id, req.Body.Name, req.Body.Definition)
	if err != nil {
		return nil, Error(err, req.Id)
	}
	return api.ReplaceWorkflow200JSONResponse(v.body(w)), nil
}

// UpdateWorkflow changes the members the body holds, today only enabled.
func (h Handler) UpdateWorkflow(ctx context.Context, req api.UpdateWorkflowRequestObject) (api.UpdateWorkflowResponseObject, error) {
	v, err := h.view(ctx, req.Id)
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
		return nil, Error(err, req.Id)
	}
	return api.UpdateWorkflow200JSONResponse(v.body(w)), nil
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

// Error turns workflows.ErrNotFound for the workflow id into its 404, and
// leaves any other error to answer 500.
func Error(err error, id uuid.UUID) error {
	if errors.Is(err, workflows.ErrNotFound) {
		return problem.New(http.StatusNotFound, api.CodeWorkflowNotFound, "You have no workflow "+id.String()+".")
	}
	return err
}

// view is what the body of a workflow needs besides the workflow: the
// connections of the caller and the newest run of its workflows.
type view struct {
	nodes     *node.Registry
	connected []connections.Connection
	latest    map[uuid.UUID]runs.Run
}

// view reads what the bodies of the workflows ids need. A route that
// writes calls it before the write: a failure after it would answer 500 for
// a workflow that was saved, and the client would send it again.
func (h Handler) view(ctx context.Context, ids ...uuid.UUID) (view, error) {
	caller := session.Caller(ctx).ID
	connected, err := h.Connections.List(ctx, caller)
	if err != nil {
		return view{}, err
	}
	latest, err := h.Runs.Latest(ctx, caller, ids)
	if err != nil {
		return view{}, err
	}
	return view{nodes: h.Nodes, connected: connected, latest: latest}, nil
}

// body is w as the API shows it to its user: without the id of that user, who
// is always the caller.
func (c view) body(w workflows.Workflow) api.Workflow {
	blockedBy := []api.WorkflowBlock{} // sent as [], not null
	for _, b := range connections.Blocks(c.connected, w.Definition.OAuth2Services(c.nodes)) {
		blockedBy = append(blockedBy, api.WorkflowBlock{Service: b.Service, Reason: api.WorkflowBlockReason(b.Reason)})
	}
	body := api.Workflow{
		Id: w.ID, Name: w.Name, Enabled: w.Enabled, BlockedBy: blockedBy, Definition: w.Definition,
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
	if r, ok := c.latest[w.ID]; ok {
		body.LastRun = &api.LastRun{Id: r.ID, Status: api.RunStatus(r.Status), CreatedAt: r.CreatedAt}
	}
	return body
}
