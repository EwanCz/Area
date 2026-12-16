// Package events stores the events the services report and queues the job that
// turns each one into workflow runs.
package events

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/queue"
)

// Event is one occurrence a service reported, as stored in the table events.
// Service, Subscription and ProviderID together identify it.
type Event struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	Service      string
	Subscription string      // where the service reports from, e.g. a GitHub App installation
	Resource     string      // what inside Subscription it concerns, e.g. a repository id; not part of its identity
	ProviderID   string      // the id the service gives this occurrence
	Type         string      // the type id of the trigger it fires
	Data         node.Values `gorm:"serializer:json"` // the values of the trigger's keys
	ReceivedAt   time.Time   `gorm:"default:now()"`
}

// ProcessArgs is the job that turns a stored event into workflow runs.
type ProcessArgs struct {
	EventID uuid.UUID `json:"event_id"`
}

// Kind names the job in the queue.
func (ProcessArgs) Kind() string { return "process-event" }

// PurgeArgs is the job that deletes the events kept long enough. It carries
// nothing: the retention is read by the worker that runs it.
type PurgeArgs struct{}

// Kind names the job in the queue.
func (PurgeArgs) Kind() string { return "purge-events" }

// Store writes the table events.
type Store struct {
	db    *gorm.DB
	queue *queue.Inserter
}

// NewStore returns a Store on db, a database the migrations were applied to.
func NewStore(db *gorm.DB) (*Store, error) {
	q, err := queue.NewInserter(db)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, queue: q}, nil
}

// Save stores e and queues its job in one transaction, so neither exists
// without the other. It reports false, without an error, when the same
// occurrence is already stored: nothing is written or queued then.
func (s *Store) Save(ctx context.Context, e *Event) (bool, error) {
	created, err := s.queue.CreateOnce(ctx, s.db, e, eventKey, processJob(e))
	if err != nil {
		return false, fmt.Errorf("saving an event: %w", err)
	}
	return created, nil
}

// SaveAll stores each event of list and queues its job, then runs after in the
// same transaction: either everything is written, or nothing is. It returns
// how many events were new; one already stored (the same service, subscription
// and provider id) writes and queues nothing, as for Save. after lets a poll
// move its cursor in that transaction.
//
// The events are written in the order of their identity, whatever the order of
// list: two polls that found the same occurrences in opposite orders would
// otherwise each hold a row the other waits for, and PostgreSQL would abort one
// of them with a deadlock.
func (s *Store) SaveAll(ctx context.Context, list []*Event, after func(tx *gorm.DB) error) (int, error) {
	list = slices.SortedFunc(slices.Values(list), func(a, b *Event) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Subscription, b.Subscription), cmp.Compare(a.ProviderID, b.ProviderID))
	})
	created := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, e := range list {
			ok, err := s.queue.CreateOnceTx(ctx, tx, e, eventKey, processJob(e))
			if err != nil {
				return err
			}
			if ok {
				created++
			}
		}
		if after != nil {
			return after(tx)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("saving the events of a poll: %w", err)
	}
	return created, nil
}

// eventKey is what identifies an occurrence in the table events.
var eventKey = []string{"service", "subscription", "provider_id"}

// processJob returns the job that turns e into runs, built once e has its id.
func processJob(e *Event) func() river.JobArgs {
	return func() river.JobArgs { return ProcessArgs{EventID: e.ID} }
}

// ErrNotFound is returned for an event that is not stored, such as one deleted
// once kept long enough.
var ErrNotFound = errors.New("event not found")

// Get returns the stored event id, or ErrNotFound. An event belongs to no
// user: the caller decides whose workflows it starts.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (Event, error) {
	var e Event
	err := s.db.WithContext(ctx).Where("id = ?", id).Take(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("reading an event: %w", err)
	}
	return e, nil
}

// DeleteBatch is how many events one DELETE removes: a purge of a large
// backlog is many short statements, never one that holds the table.
const DeleteBatch = 1000

// DeleteBefore deletes the events received strictly before cutoff, in batches
// of DeleteBatch, and returns how many it deleted. An event received exactly
// at cutoff stays. The runs an event started are kept, with no event
// (runs.event_id is set to null). On an error or a cancelled ctx it returns
// the number deleted so far: each batch is committed, so a later call carries
// on from there.
func (s *Store) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	var total int64
	for {
		res := s.db.WithContext(ctx).Exec(
			"DELETE FROM events WHERE id IN (SELECT id FROM events WHERE received_at < ? ORDER BY received_at LIMIT ?)",
			cutoff, DeleteBatch)
		if res.Error != nil {
			return total, fmt.Errorf("deleting old events: %w", res.Error)
		}
		total += res.RowsAffected
		if res.RowsAffected < DeleteBatch {
			return total, nil
		}
	}
}
