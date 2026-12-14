package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// processWorker works the process-event job: it turns one stored event into a
// queued run of each enabled workflow that watches what the event concerns.
type processWorker struct {
	river.WorkerDefaults[events.ProcessArgs]
	events    *events.Store
	workflows *workflows.Store
	runs      *runs.Store
	registry  *node.Registry
	logger    *slog.Logger
}

// Work returns an error only when the event or the workflows could not be
// read, or a run could not be recorded: River then runs the job again, and
// the runs already recorded are not recorded twice (one per event and
// workflow). An event deleted, of an unknown trigger type, or that no
// workflow watches, completes the job with no run.
//
// The workflows are found through what each one watches, recorded when it was
// enabled after checking the user may see it (workflows.Store.Watching):
// never through what the trigger's parameters name, which a user may type for
// a place they cannot see. The event's data is never logged: it holds a third
// party's text, such as the title of a pull request in a private repository.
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
	if e.Resource == "" {
		// Watching would compare it with the watches of every subscription of
		// the service: an event that does not say what it concerns starts
		// nothing, like those stored before events had a resource.
		log.Warn("event without a resource, nothing to start", "type", e.Type)
		return nil
	}
	list, err := w.workflows.Watching(ctx, e.Service, e.Resource, e.Type)
	if err != nil {
		return fmt.Errorf("finding the workflows of event %s: %w", id, err)
	}
	matcher, narrows := trigger.(node.Matcher)
	queued := 0
	for _, wf := range list {
		if narrows && !matcher.Matches(wf.Definition.Trigger.Params, e.Data) {
			continue
		}
		r, created, err := w.runs.Create(ctx, wf, &e.ID, e.Data)
		if err != nil {
			return fmt.Errorf("queueing a run of workflow %s for event %s: %w", wf.ID, id, err)
		}
		if created {
			queued++
			log.Info("run queued", "workflow_id", wf.ID, "run_id", r.ID)
		}
	}
	log.Info("event processed", "type", e.Type, "watching", len(list), "queued", queued)
	return nil
}
