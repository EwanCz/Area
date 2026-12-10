// Package runs records the runs of the workflows and queues the job that
// executes each one. Recording a run never executes a node: the worker does,
// later, from the job.
package runs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/queue"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// Status is how far a run went: queued, then running, then succeeded or
// failed.
type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

// ErrNotFound is returned for a run that does not exist or belongs to another
// user: the two answer the same, so a run's existence is never revealed to
// someone else.
var ErrNotFound = errors.New("run not found")

// Run is one run of a workflow, as stored in the table runs.
type Run struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	WorkflowID uuid.UUID `gorm:"type:uuid"`
	UserID     uuid.UUID `gorm:"type:uuid"`
	// EventID is the event that started the run; nil once that event is
	// deleted.
	EventID     *uuid.UUID  `gorm:"type:uuid"`
	TriggerData node.Values `gorm:"serializer:json"` // the values of the trigger's keys
	Status      Status
	Error       *string   // why a failed run failed
	CreatedAt   time.Time `gorm:"default:now()"`
}

// ExecuteArgs is the job that executes a recorded run. It holds the run's id
// only: the worker reads the rest from the database, so no trigger data or
// secret travels through the queue.
type ExecuteArgs struct {
	RunID uuid.UUID `json:"run_id"`
}

// Kind names the job in the queue.
func (ExecuteArgs) Kind() string { return "run-workflow" }

// Store reads and writes the table runs.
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

// Create records a queued run of w, started by the event eventID (nil for a
// run no event started) with the data its trigger published, and queues its
// ExecuteArgs job, in one transaction: neither exists without the other. It
// returns the run, or false without an error when eventID already started w:
// nothing is written or queued then.
func (s *Store) Create(ctx context.Context, w workflows.Workflow, eventID *uuid.UUID, trigger node.Values) (Run, bool, error) {
	if trigger == nil {
		trigger = node.Values{} // the column refuses null
	}
	r := Run{WorkflowID: w.ID, UserID: w.UserID, EventID: eventID, TriggerData: trigger, Status: StatusQueued}
	created := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		insert := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "event_id"}, {Name: "workflow_id"}},
			DoNothing: true,
		}).Create(&r)
		if insert.Error != nil {
			return fmt.Errorf("inserting the run: %w", insert.Error)
		}
		if insert.RowsAffected == 0 {
			return nil
		}
		if err := s.queue.InsertTx(ctx, tx, ExecuteArgs{RunID: r.ID}); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return Run{}, false, fmt.Errorf("creating a run: %w", err)
	}
	if !created {
		return Run{}, false, nil
	}
	return r, true, nil
}

// Get returns the run id of the user userID, or ErrNotFound.
func (s *Store) Get(ctx context.Context, userID, id uuid.UUID) (Run, error) {
	var r Run
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, fmt.Errorf("reading a run: %w", err)
	}
	return r, nil
}

// List returns one page of the runs of the workflow workflowID of the user
// userID, newest first, and how many runs it has in all. The two are read by
// two queries, so a run created between them can make total one larger than
// the pages hold. A workflow of another user has no runs here: the caller
// checks the workflow exists first.
func (s *Store) List(ctx context.Context, userID, workflowID uuid.UUID, limit, offset int) ([]Run, int64, error) {
	var total int64
	err := s.db.WithContext(ctx).Model(&Run{}).Where("workflow_id = ? AND user_id = ?", workflowID, userID).Count(&total).Error
	if err != nil {
		return nil, 0, fmt.Errorf("counting runs: %w", err)
	}
	var page []Run
	err = s.db.WithContext(ctx).Where("workflow_id = ? AND user_id = ?", workflowID, userID).
		Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&page).Error
	if err != nil {
		return nil, 0, fmt.Errorf("listing runs: %w", err)
	}
	return page, total, nil
}
