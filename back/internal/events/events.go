// Package events stores the events the services report and queues the job that
// turns each one into workflow runs.
package events

import (
	"context"
	"errors"
	"fmt"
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
	created, err := s.queue.CreateOnce(ctx, s.db, e, []string{"service", "subscription", "provider_id"},
		func() river.JobArgs { return ProcessArgs{EventID: e.ID} })
	if err != nil {
		return false, fmt.Errorf("saving an event: %w", err)
	}
	return created, nil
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
