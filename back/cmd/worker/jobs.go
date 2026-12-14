package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// executeWorker works the run-workflow job: it executes one recorded run with
// the engine and records how it ended.
type executeWorker struct {
	river.WorkerDefaults[runs.ExecuteArgs]
	runs      *runs.Store
	workflows *workflows.Store
	engine    *engine.Engine
	logger    *slog.Logger
}

// Work returns an error only when the outcome could not be recorded: River
// then runs the job again. A run that ends failed is recorded, and its job
// completes, so a failed run is never retried by the queue.
func (w *executeWorker) Work(ctx context.Context, job *river.Job[runs.ExecuteArgs]) error {
	id := job.Args.RunID
	log := w.logger.With("run_id", id, "job_id", job.ID, "attempt", job.Attempt)

	run, err := w.runs.Start(ctx, id)
	switch {
	case errors.Is(err, runs.ErrEnded):
		log.Info("run already ended, nothing to do")
		return nil
	case errors.Is(err, runs.ErrNotFound):
		log.Info("run deleted before it was executed")
		return nil
	case err != nil:
		return fmt.Errorf("starting run %s: %w", id, err)
	}

	wf, err := w.workflows.Get(ctx, run.UserID, run.WorkflowID)
	if errors.Is(err, workflows.ErrNotFound) {
		log.Info("workflow deleted before its run was executed")
		return nil // deleting the workflow deleted the run (ON DELETE CASCADE)
	}
	if err != nil {
		return fmt.Errorf("reading the workflow of run %s: %w", id, err)
	}

	log.Info("run started", "workflow_id", wf.ID)
	e := *w.engine // a copy per run, so the nodes log the run id
	e.Logger = log
	res := e.Run(ctx, run.UserID, wf.Definition, run.TriggerData)

	// The outcome is recorded even when the stop of the worker cancelled ctx:
	// a run cut by the stop ends failed rather than running its reactions again.
	if err := w.runs.Finish(context.WithoutCancel(ctx), id, res); err != nil {
		return fmt.Errorf("recording the end of run %s: %w", id, err)
	}
	log.Info("run ended", "status", res.Status, "err", res.Err)
	return nil
}
