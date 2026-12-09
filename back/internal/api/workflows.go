package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/workflows"
)

// workflowsPath prefixes the path of one workflow, as its Location header
// gives it.
const workflowsPath = basePath + "/workflows/"

// The page of GET /workflows: defaultPageSize when the client sets no limit,
// at most maxPageSize, as back/openapi.yaml documents.
const (
	defaultPageSize = 20
	maxPageSize     = 100
)

func (s *Server) ListWorkflows(ctx context.Context, req ListWorkflowsRequestObject) (ListWorkflowsResponseObject, error) {
	limit, offset := defaultPageSize, 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	// The generated code checks the type of a parameter, not its range.
	if limit < 1 || limit > maxPageSize || offset < 0 {
		return nil, NewError(http.StatusBadRequest, CodeRequestInvalidParameter,
			fmt.Sprintf("limit is 1 to %d, and offset 0 or more.", maxPageSize))
	}
	list, total, err := s.Workflows.List(ctx, caller(ctx).ID, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]Workflow, len(list))
	for i, w := range list {
		items[i] = workflowBody(w)
	}
	return ListWorkflows200JSONResponse{Items: items, Total: int(total)}, nil
}

func (s *Server) CreateWorkflow(ctx context.Context, req CreateWorkflowRequestObject) (CreateWorkflowResponseObject, error) {
	if err := s.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	w := workflows.Workflow{UserID: caller(ctx).ID, Name: req.Body.Name, Definition: req.Body.Definition}
	if err := s.Workflows.Create(ctx, &w); err != nil {
		return nil, err
	}
	return CreateWorkflow201JSONResponse{
		Body:    workflowBody(w),
		Headers: CreateWorkflow201ResponseHeaders{Location: workflowsPath + w.ID.String()},
	}, nil
}

func (s *Server) GetWorkflow(ctx context.Context, req GetWorkflowRequestObject) (GetWorkflowResponseObject, error) {
	w, err := s.Workflows.Get(ctx, caller(ctx).ID, req.Id)
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return GetWorkflow200JSONResponse(workflowBody(w)), nil
}

func (s *Server) ReplaceWorkflow(ctx context.Context, req ReplaceWorkflowRequestObject) (ReplaceWorkflowResponseObject, error) {
	if err := s.checkWorkflow(req.Body.Name, req.Body.Definition); err != nil {
		return nil, err
	}
	w, err := s.Workflows.Replace(ctx, caller(ctx).ID, req.Id, req.Body.Name, req.Body.Definition)
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return ReplaceWorkflow200JSONResponse(workflowBody(w)), nil
}

// UpdateWorkflow changes the members the body holds, today only enabled.
func (s *Server) UpdateWorkflow(ctx context.Context, req UpdateWorkflowRequestObject) (UpdateWorkflowResponseObject, error) {
	var (
		w   workflows.Workflow
		err error
	)
	if req.Body.Enabled != nil {
		w, err = s.Workflows.SetEnabled(ctx, caller(ctx).ID, req.Id, *req.Body.Enabled)
	} else {
		w, err = s.Workflows.Get(ctx, caller(ctx).ID, req.Id)
	}
	if err != nil {
		return nil, workflowError(err, req.Id)
	}
	return UpdateWorkflow200JSONResponse(workflowBody(w)), nil
}

func (s *Server) DeleteWorkflow(ctx context.Context, req DeleteWorkflowRequestObject) (DeleteWorkflowResponseObject, error) {
	if err := s.Workflows.Delete(ctx, caller(ctx).ID, req.Id); err != nil {
		return nil, err
	}
	return DeleteWorkflow204Response{}, nil
}

// checkWorkflow answers 422 with every rule the workflow breaks, before the
// store is called.
func (s *Server) checkWorkflow(name string, d workflows.Definition) error {
	problems := append(workflows.ValidateName(name), workflows.Validate(d, s.Nodes)...)
	if len(problems) == 0 {
		return nil
	}
	fields := make([]ProblemField, len(problems))
	for i, p := range problems {
		fields[i] = ProblemField{Detail: p.Message}
		if p.Step != "" {
			fields[i].Step = new(p.Step)
		}
		if p.Param != "" {
			fields[i].Field = new(p.Param)
		}
	}
	return NewError(http.StatusUnprocessableEntity, CodeWorkflowInvalid, "The workflow breaks a rule.", fields...)
}

// workflowError turns workflows.ErrNotFound into its 404, and leaves any
// other error to answer 500.
func workflowError(err error, id uuid.UUID) error {
	if errors.Is(err, workflows.ErrNotFound) {
		return NewError(http.StatusNotFound, CodeWorkflowNotFound, "You have no workflow "+id.String()+".")
	}
	return err
}

// workflowBody is w as the API shows it: without the id of its user, who is
// always the caller.
func workflowBody(w workflows.Workflow) Workflow {
	return Workflow{
		Id: w.ID, Name: w.Name, Enabled: w.Enabled, Definition: w.Definition,
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
}
