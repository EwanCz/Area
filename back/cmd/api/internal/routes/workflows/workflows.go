// Package workflows lists, creates, changes and deletes the workflows of the
// session's user.
package workflows

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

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

// watchBudget bounds the whole check of what an enabled workflow watches:
// the token of the user, refreshed if need be, and every call to the service.
// A variable so that a test does not wait for it.
var watchBudget = 20 * time.Second

// Handler implements the operations on workflows.
type Handler struct {
	Store       *workflows.Store
	Nodes       *node.Registry // the node types a workflow may use
	Connections *connections.Store
	Runs        *runs.Store // the newest run each workflow shows
	// Tokens returns a valid access token of a user for a service, as
	// connections.Tokens does: the trigger of a workflow being enabled checks
	// what it watches with it.
	Tokens func(ctx context.Context, userID uuid.UUID, service string) (string, error)
	// HTTP is the shared client of every call to a third party
	// (httpclient.New): the trigger's node calls its service with it.
	HTTP *http.Client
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
	w, err := h.checkedWrite(ctx, req.Id, func(ctx context.Context, current workflows.Workflow) (workflows.Workflow, error) {
		var src *workflows.Source
		if current.Enabled {
			var err error
			if src, err = h.source(ctx, req.Body.Definition.Trigger); err != nil {
				return workflows.Workflow{}, err
			}
		}
		return h.Store.Replace(ctx, current, req.Body.Name, req.Body.Definition, src)
	})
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
	caller := session.Caller(ctx).ID
	switch {
	case req.Body.Enabled == nil:
		w, err = h.Store.Get(ctx, caller, req.Id)
	case *req.Body.Enabled:
		w, err = h.checkedWrite(ctx, req.Id, func(ctx context.Context, current workflows.Workflow) (workflows.Workflow, error) {
			src, err := h.source(ctx, current.Definition.Trigger)
			if err != nil {
				return workflows.Workflow{}, err
			}
			return h.Store.Enable(ctx, current, src)
		})
	default:
		w, err = h.Store.Disable(ctx, caller, req.Id) // no check: a broken connection can still be turned off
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

// checkedWrite reads the workflow id of the caller and hands it to write,
// which checks what it needs, then writes. The check calls a service outside
// any transaction, so the workflow may be written meanwhile: write then
// answers workflows.ErrChanged, and the whole is done once more. Both tries
// share watchBudget.
func (h Handler) checkedWrite(ctx context.Context, id uuid.UUID, write func(ctx context.Context, current workflows.Workflow) (workflows.Workflow, error)) (w workflows.Workflow, err error) {
	ctx, cancel := context.WithTimeout(ctx, watchBudget)
	defer cancel()
	for range 2 {
		current, err := h.Store.Get(ctx, session.Caller(ctx).ID, id)
		if err != nil {
			return workflows.Workflow{}, err
		}
		if w, err = write(ctx, current); !errors.Is(err, workflows.ErrChanged) {
			return w, err
		}
	}
	return w, err
}

// source asks the node of trigger what the caller's workflow watches, and
// returns nil for a node that watches nothing. It answers 409 when the caller
// has no working connection to the node's service, 422 when the caller may
// not watch what the trigger names, and 502 when the service fails, all
// before anything is written.
func (h Handler) source(ctx context.Context, trigger workflows.Step) (*workflows.Source, error) {
	n, err := h.Nodes.Node(trigger.Type)
	if err != nil {
		return nil, err // the workflow was validated when saved
	}
	watcher, ok := n.(node.Watcher)
	if !ok {
		return nil, nil
	}
	var tokenErr error // the token is read before the service is called
	in, err := h.Nodes.Input(n, trigger.Params, h.HTTP, slog.Default(), func(ctx context.Context, service string) (string, error) {
		token, err := h.Tokens(ctx, session.Caller(ctx).ID, service)
		tokenErr = err
		return token, err
	})
	if err != nil {
		return nil, err
	}
	service := n.Definition().Service()
	watch, err := watcher.Watch(ctx, in)
	switch {
	case errors.Is(tokenErr, connections.ErrBlocked):
		return nil, problem.New(http.StatusConflict, api.CodeConnectionRequired,
			"Connect "+service+" (again): enabling the workflow checks what its trigger watches with it.")
	case tokenErr != nil:
		return nil, tokenErr
	case errors.Is(err, node.ErrNotWatchable):
		refused := api.ProblemField{Step: new(trigger.ID), Detail: "you may not watch it"}
		var field node.FieldError
		if errors.As(err, &field) {
			refused.Field, refused.Detail = new(field.Param), field.Message
		}
		return nil, problem.New(http.StatusUnprocessableEntity, api.CodeWorkflowSourceUnreachable,
			"You may not watch what the trigger names.", refused)
	case err != nil:
		slog.WarnContext(ctx, "checking what a workflow watches", "service", service, "err", err)
		return nil, problem.New(http.StatusBadGateway, api.CodeServiceUnavailable, service+" did not answer the check; try again later.")
	}
	_, polled := n.(node.Poller)
	return &workflows.Source{Service: service, Watch: watch, Polled: polled}, nil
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
