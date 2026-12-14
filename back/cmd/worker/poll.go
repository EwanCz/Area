package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/polls"
	"github.com/EwanCz/Area/back/internal/workflows"
)

const (
	// pollBudget bounds one poll: the calls to the service, one per page and
	// per message. It stays under defaultJobTimeout, so the poll ends by its
	// own deadline with its error, not cut by the queue.
	pollBudget = 4 * time.Minute
	// cursorMargin is how far behind its own start a completed poll leaves the
	// cursor, so an email whose date is slightly older than the poll that
	// could have seen it is read by the next one. The events are stored once
	// per id, so the overlap starts nothing twice. **Provisional**: the trial
	// on a real mailbox fixes it (ADR 0011).
	cursorMargin = 5 * time.Minute
)

// pollWorker works the poll job: it asks the service of a key what arrived
// since the cursor, stores it as events, and moves the cursor.
type pollWorker struct {
	river.WorkerDefaults[polls.Args]
	polls     *polls.Store
	events    *events.Store
	workflows *workflows.Store
	registry  *node.Registry
	// tokens serves the token of a workflow's owner to the trigger.
	tokens engine.TokenSource
	logger *slog.Logger
}

// Work polls the key of the job with the token of the oldest enabled workflow
// that watches it whose owner can still be served: the key names a mailbox the
// owner of each of those workflows proved they reach when they enabled it. An
// owner whose connection is broken, or whose token now belongs to another
// account (node.ErrWatchChanged), is passed over for the next one; when none
// can poll, nothing is stored and the cursor stays, so the owner who connects
// again is read from where the poll stood.
//
// The events and the new cursor are written in one transaction: a poll that
// fails or is cut stores nothing and moves nothing, and the next one reads the
// same window. The cursor moves only when the poll read everything it found
// (node.PollResult.Complete), to its own start less cursorMargin. An error is
// returned, and the job is not retried by the queue: the scheduler queues the
// key again at its next period.
//
// What a poll found is a third party's text, never logged.
func (w *pollWorker) Work(ctx context.Context, job *river.Job[polls.Args]) error {
	key := job.Args
	log := w.logger.With("service", key.Service, "job_id", job.ID)

	since, err := w.polls.Since(ctx, key)
	if errors.Is(err, polls.ErrNotFound) {
		log.Info("poll of a key nothing watches any more")
		return nil
	}
	if err != nil {
		return err
	}
	owners, err := w.workflows.WatchingKey(ctx, key.Service, key.Subscription)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, pollBudget)
	defer cancel()
	started := time.Now()
	found, err := w.pollOne(ctx, owners, key, since, log)
	if err != nil || found == nil {
		return err
	}
	res := found.PollResult

	list := make([]*events.Event, len(res.Occurrences))
	for i, o := range res.Occurrences {
		list[i] = &events.Event{Service: key.Service, Subscription: key.Subscription, Resource: found.resource,
			ProviderID: o.ID, Type: found.triggerType, Data: o.Data}
	}
	var advance func(tx *gorm.DB) error
	if res.Complete {
		advance = func(tx *gorm.DB) error { return polls.Advance(tx, key, started.Add(-cursorMargin)) }
	} else {
		log.Warn("poll stopped at its bound with more to read: the cursor stays", "found", len(list))
	}
	created, err := w.events.SaveAll(ctx, list, advance)
	if err != nil {
		return err
	}
	log.Info("poll done", "found", len(list), "new", created, "complete", res.Complete)
	return nil
}

// pollFound is what a poll found, with the type of the trigger that found it and
// the resource its owner recorded when the workflow was enabled, which is what
// the events must say they concern.
type pollFound struct {
	node.PollResult
	triggerType string
	resource    string
}

// pollOne polls with each owner in turn until one can. It returns nil, with no
// error, when no owner could poll. An error of the service stops it, since the
// next owner would meet the same one.
func (w *pollWorker) pollOne(ctx context.Context, owners []workflows.Watched, key polls.Args, since time.Time, log *slog.Logger) (*pollFound, error) {
	var changed, blocked int
	for _, owner := range owners {
		trigger, err := w.registry.Node(owner.Definition.Trigger.Type)
		poller, isPoller := trigger.(node.Poller)
		if err != nil || !isPoller {
			log.Warn("workflow skipped: its trigger is not one that is polled", "workflow_id", owner.ID, "type", owner.Definition.Trigger.Type)
			continue
		}
		in, err := triggerInput(w.registry, w.tokens, trigger, owner.Workflow, log)
		if err != nil {
			return nil, fmt.Errorf("building the input of workflow %s: %w", owner.ID, err)
		}
		res, err := poller.Poll(ctx, in, node.Watch{Subscription: key.Subscription, Resource: owner.Resource}, since)
		switch {
		case err == nil:
			return &pollFound{PollResult: res, triggerType: owner.Definition.Trigger.Type, resource: owner.Resource}, nil
		case errors.Is(err, node.ErrWatchChanged):
			changed++
		case errors.Is(err, connections.ErrBlocked):
			blocked++
		default:
			return nil, fmt.Errorf("polling: %w", err)
		}
	}
	log.Info("no owner could poll, nothing stored and the cursor stays", "owners", len(owners), "account_changed", changed, "connection_broken", blocked)
	return nil, nil
}
