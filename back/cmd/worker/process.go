package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// recheckBudget bounds one check, with a workflow's owner's token, that the
// owner may still see what the workflow watches: the token, refreshed if need
// be, and every call to the service. It leaves River's job timeout (1 min by
// default) room for more than one check.
const recheckBudget = 20 * time.Second

// processWorker works the process-event job: it turns one stored event into a
// queued run of each enabled workflow that watches what the event concerns
// and whose owner may still see it.
type processWorker struct {
	river.WorkerDefaults[events.ProcessArgs]
	events    *events.Store
	workflows *workflows.Store
	runs      *runs.Store
	registry  *node.Registry
	// tokens serves the token of a workflow's owner to the trigger's
	// node.Rechecker.
	tokens engine.TokenSource
	logger *slog.Logger
}

// Work records a queued run of each workflow the event starts. The workflows
// are found through what each one watches, recorded when it was enabled after
// checking the user may see it (workflows.Store.Watching): never through what
// the trigger's parameters name, which a user may type for a place they
// cannot see. When the trigger is a node.Rechecker, the owner's access is
// checked again before each run, so a user who lost it gets no run.
//
// A workflow the service refuses is skipped, logged, with no run. A workflow
// whose check or run could not be done (the service failing, the owner's
// connection missing, the database) does not stop the others: Work returns
// the errors once every workflow was tried, River runs the job again, and the
// workflows the event already started are left out then, unchecked. An event
// deleted, of an unknown trigger type, or that no workflow watches (one
// without a resource included), completes the job with no run.
//
// The event's data is never logged: it holds a third party's text, such as
// the title of a pull request in a private repository.
func (w *processWorker) Work(ctx context.Context, job *river.Job[events.ProcessArgs]) error {
	id := job.Args.EventID
	log := w.logger.With("event_id", id, "job_id", job.ID, "attempt", job.Attempt)

	e, err := w.events.Get(ctx, id)
	if errors.Is(err, events.ErrNotFound) {
		log.Info("event deleted before it was processed")
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading event %s: %w", id, err)
	}
	trigger, err := w.registry.Node(e.Type)
	if err != nil {
		log.Warn("event of a trigger type no node has, nothing to start", "type", e.Type)
		return nil
	}
	list, err := w.workflows.Watching(ctx, e.Service, e.Resource, e.Type)
	if err != nil {
		return fmt.Errorf("finding the workflows of event %s: %w", id, err)
	}
	started, err := w.runs.StartedBy(ctx, e.ID)
	if err != nil {
		return fmt.Errorf("reading the runs of event %s: %w", id, err)
	}
	matcher, narrows := trigger.(node.Matcher)
	var failed []error
	queued := 0
	for _, wf := range list {
		if slices.Contains(started, wf.ID) || narrows && !matcher.Matches(wf.Definition.Trigger.Params, e.Data) {
			continue
		}
		err := w.recheck(ctx, trigger, wf, e)
		if errors.Is(err, node.ErrNotWatchable) {
			log.Info("workflow skipped: its user may no longer see what it watches", "workflow_id", wf.ID)
			continue
		}
		if err != nil {
			log.Warn("could not check the workflow's access, the job will run again", "workflow_id", wf.ID, "err", err)
			failed = append(failed, fmt.Errorf("checking workflow %s: %w", wf.ID, err))
			continue
		}
		r, created, err := w.runs.Create(ctx, wf, &e.ID, e.Data)
		if err != nil {
			failed = append(failed, fmt.Errorf("queueing a run of workflow %s: %w", wf.ID, err))
			continue
		}
		if created {
			queued++
			log.Info("run queued", "workflow_id", wf.ID, "run_id", r.ID)
		}
	}
	log.Info("event processed", "type", e.Type, "watching", len(list), "queued", queued, "failed", len(failed))
	if len(failed) > 0 {
		return fmt.Errorf("event %s: %w", id, errors.Join(failed...))
	}
	return nil
}

// recheck asks trigger, when it is a node.Rechecker, whether the owner of wf
// may still see what the event concerns, with the owner's token, within
// recheckBudget. A trigger that is not one answers nil: the check of the
// enabling stands.
func (w *processWorker) recheck(ctx context.Context, trigger node.Node, wf workflows.Workflow, e events.Event) error {
	rechecker, ok := trigger.(node.Rechecker)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, recheckBudget)
	defer cancel()
	in, err := w.registry.Input(trigger, wf.Definition.Trigger.Params, nil, w.logger, func(ctx context.Context, service string) (string, error) {
		return w.tokens(ctx, wf.UserID, service)
	})
	if err != nil {
		return err
	}
	return rechecker.Recheck(ctx, in, node.Watch{Subscription: e.Subscription, Resource: e.Resource})
}
