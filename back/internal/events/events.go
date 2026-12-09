// Package events stores the events the services report and queues the job that
// turns each one into workflow runs.
package events

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/EwanCz/Area/back/internal/node"
)

// Event is one occurrence a service reported, as stored in the table events.
// Service, Subscription and ProviderID together identify it.
type Event struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	Service      string
	Subscription string      // where the service reports from, e.g. a GitHub App installation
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
	queue *river.Client[*sql.Tx]
}

// NewStore returns a Store on db, a database the migrations were applied to.
func NewStore(db *gorm.DB) (*Store, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("getting the connection pool: %w", err)
	}
	// This client only inserts jobs: it is never started.
	queue, err := river.NewClient(riverdatabasesql.New(sqlDB), &river.Config{})
	if err != nil {
		return nil, fmt.Errorf("creating the queue client: %w", err)
	}
	return &Store{db: db, queue: queue}, nil
}

// Save stores e and queues its job in one transaction, so neither exists
// without the other. It reports false, without an error, when the same
// occurrence is already stored: nothing is written or queued then.
func (s *Store) Save(ctx context.Context, e *Event) (bool, error) {
	created := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		insert := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "service"}, {Name: "subscription"}, {Name: "provider_id"}},
			DoNothing: true,
		}).Create(e)
		if insert.Error != nil {
			return fmt.Errorf("inserting the event: %w", insert.Error)
		}
		if insert.RowsAffected == 0 {
			return nil
		}
		sqlTx, ok := tx.Statement.ConnPool.(*sql.Tx)
		if !ok {
			return errors.New("the connection of the transaction is not a *sql.Tx")
		}
		if _, err := s.queue.InsertTx(ctx, sqlTx, ProcessArgs{EventID: e.ID}, nil); err != nil {
			return fmt.Errorf("queueing the event: %w", err)
		}
		created = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("saving an event: %w", err)
	}
	return created, nil
}
