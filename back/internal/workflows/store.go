package workflows

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/polls"
)

// ErrNotFound is returned for a workflow that does not exist or belongs to
// another user: the two answer the same, so a workflow's existence is never
// revealed to someone else.
var ErrNotFound = errors.New("workflow not found")

// Store reads and writes the table workflows.
type Store struct{ db *gorm.DB }

// NewStore returns a Store on db, a database the migrations were applied to.
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// Create inserts w and fills in its ID and timestamps.
func (s *Store) Create(ctx context.Context, w *Workflow) error {
	if err := s.db.WithContext(ctx).Create(w).Error; err != nil {
		return fmt.Errorf("creating a workflow: %w", err)
	}
	return nil
}

// Get returns the workflow id of the user userID, or ErrNotFound.
func (s *Store) Get(ctx context.Context, userID, id uuid.UUID) (Workflow, error) {
	var w Workflow
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Take(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Workflow{}, ErrNotFound
	}
	if err != nil {
		return Workflow{}, fmt.Errorf("reading a workflow: %w", err)
	}
	return w, nil
}

// List returns one page of the workflows of the user userID, oldest first,
// and how many workflows the user has in all. The two are read by two
// queries, so a workflow created between them can make total one larger
// than the pages hold.
func (s *Store) List(ctx context.Context, userID uuid.UUID, limit, offset int) ([]Workflow, int64, error) {
	var total int64
	if err := s.db.WithContext(ctx).Model(&Workflow{}).Where("user_id = ?", userID).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("counting workflows: %w", err)
	}
	var page []Workflow
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("created_at, id").Limit(limit).Offset(offset).Find(&page).Error
	if err != nil {
		return nil, 0, fmt.Errorf("listing workflows: %w", err)
	}
	return page, total, nil
}

// ErrChanged is returned by a write that depends on what a check read, when
// the workflow was written since it was read: nothing is written, and the
// caller checks again.
var ErrChanged = errors.New("the workflow changed since it was checked")

// Source is what an enabled workflow watches: the service of its trigger and
// the node.Watch its connector returned. It names no service of its own.
type Source struct {
	Service string
	node.Watch
	// Polled is true for a trigger found by polling (node.Poller): enabling the
	// workflow then creates the cursor of its key (package polls).
	Polled bool
}

// watchRow is the row of workflow_watches of one enabled workflow.
type watchRow struct {
	WorkflowID   uuid.UUID `gorm:"type:uuid"`
	Service      string
	Subscription string
	Resource     string
}

func (watchRow) TableName() string { return "workflow_watches" }

// Replace sets the name and the definition of w, the workflow of w.UserID as
// the caller read it, records src, what the new trigger watches (nil when it
// watches nothing or w is disabled), and returns it as stored, or ErrNotFound.
// A workflow written since it was read answers ErrChanged.
func (s *Store) Replace(ctx context.Context, w Workflow, name string, d Definition, src *Source) (Workflow, error) {
	return s.change(ctx, w.UserID, w.ID, w.UpdatedAt, func(tx *gorm.DB, row *Workflow) error {
		row.Name, row.Definition = name, d
		return setWatch(tx, row.ID, src)
	})
}

// Enable enables w, the workflow of w.UserID as the caller read it, and
// records src, what its trigger watches (nil for a trigger that watches
// nothing), in one transaction. A workflow written since it was read answers
// ErrChanged: src may no longer be what its trigger watches.
func (s *Store) Enable(ctx context.Context, w Workflow, src *Source) (Workflow, error) {
	return s.change(ctx, w.UserID, w.ID, w.UpdatedAt, func(tx *gorm.DB, row *Workflow) error {
		row.Enabled = true
		return setWatch(tx, row.ID, src)
	})
}

// Disable disables the workflow id of the user userID and deletes what it
// watched, in one transaction.
func (s *Store) Disable(ctx context.Context, userID, id uuid.UUID) (Workflow, error) {
	return s.change(ctx, userID, id, time.Time{}, func(tx *gorm.DB, row *Workflow) error {
		row.Enabled = false
		return setWatch(tx, row.ID, nil)
	})
}

// change reads and locks the workflow id of the user userID, lets apply
// change it, then writes its name, definition and enabled state, in one
// transaction. A read whose updated_at is not read (zero for none) answers
// ErrChanged. It returns ErrNotFound, ErrChanged or the error of apply, and
// then writes nothing.
func (s *Store) change(ctx context.Context, userID, id uuid.UUID, read time.Time, apply func(tx *gorm.DB, w *Workflow) error) (Workflow, error) {
	var w Workflow
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", id, userID).Take(&w).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("reading a workflow: %w", err)
		}
		if !read.IsZero() && !w.UpdatedAt.Equal(read) {
			return ErrChanged
		}
		if err := apply(tx, &w); err != nil {
			return err
		}
		if err := tx.Model(&w).Clauses(clause.Returning{}).Select("Name", "Definition", "Enabled").Updates(&w).Error; err != nil {
			return fmt.Errorf("updating a workflow: %w", err)
		}
		return nil
	})
	if err != nil {
		return Workflow{}, err
	}
	return w, nil
}

// setWatch records src as what the workflow id watches, or deletes what it
// watched when src is nil. A key the workflow stopped watching loses its poll
// cursor when no other workflow watches it.
func setWatch(tx *gorm.DB, id uuid.UUID, src *Source) error {
	var old []watchRow
	if err := tx.Clauses(clause.Returning{}).Where("workflow_id = ?", id).Delete(&old).Error; err != nil {
		return fmt.Errorf("deleting what a workflow watched: %w", err)
	}
	if src != nil {
		row := watchRow{WorkflowID: id, Service: src.Service, Subscription: src.Subscription, Resource: src.Resource}
		if err := tx.Create(&row).Error; err != nil {
			return fmt.Errorf("recording what a workflow watches: %w", err)
		}
		if src.Polled {
			if err := polls.Track(tx, polls.Args{Service: src.Service, Subscription: src.Subscription}); err != nil {
				return err
			}
		}
	}
	for _, o := range old {
		if err := polls.Release(tx, polls.Args{Service: o.Service, Subscription: o.Subscription}); err != nil {
			return err
		}
	}
	return nil
}

// Watching returns the enabled workflows whose trigger has the type
// triggerType and that watch resource of service, for the process-event job.
// The subscription is not compared: an App reinstalled keeps its resources.
// An empty resource returns none: compared without its subscription, it would
// match the watches of every subscription of the service.
func (s *Store) Watching(ctx context.Context, service, resource, triggerType string) ([]Workflow, error) {
	if resource == "" {
		return nil, nil
	}
	var list []Workflow
	err := s.db.WithContext(ctx).
		Joins("JOIN workflow_watches s ON s.workflow_id = workflows.id").
		Where("workflows.enabled AND s.service = ? AND s.resource = ? AND workflows.definition->'trigger'->>'type' = ?", service, resource, triggerType).
		Order("workflows.created_at, workflows.id").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("listing the workflows that watch a resource: %w", err)
	}
	return list, nil
}

// maxKeyOwners bounds how many workflows WatchingKey returns.
const maxKeyOwners = 20

// Watched is an enabled workflow with the resource its watch recorded.
type Watched struct {
	Workflow `gorm:"embedded"`
	Resource string
}

// WatchingKey returns the enabled workflows that watch the key subscription of
// service, the oldest first and at most maxKeyOwners, for the poll of that
// key: each one holds the parameters of the trigger and the user whose token
// can be tried, and the resource it recorded.
func (s *Store) WatchingKey(ctx context.Context, service, subscription string) ([]Watched, error) {
	var list []Watched
	err := s.db.WithContext(ctx).Model(&Workflow{}).Select("workflows.*, s.resource").
		Joins("JOIN workflow_watches s ON s.workflow_id = workflows.id").
		Where("workflows.enabled AND s.service = ? AND s.subscription = ?", service, subscription).
		Order("workflows.created_at, workflows.id").Limit(maxKeyOwners).Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("listing the workflows that watch a key: %w", err)
	}
	return list, nil
}

// Delete deletes the workflow id of the user userID. A workflow that does
// not exist or belongs to another user is not an error: the user has no
// such workflow afterwards either way.
func (s *Store) Delete(ctx context.Context, userID, id uuid.UUID) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var watched []watchRow
		err := tx.Table("workflow_watches").Joins("JOIN workflows w ON w.id = workflow_watches.workflow_id").
			Where("w.id = ? AND w.user_id = ?", id, userID).Find(&watched).Error
		if err != nil {
			return fmt.Errorf("reading what a workflow watched: %w", err)
		}
		if err := tx.Where("id = ? AND user_id = ?", id, userID).Delete(&Workflow{}).Error; err != nil {
			return err
		}
		// The watch went with the workflow (ON DELETE CASCADE), and with it
		// the reason to poll its key.
		for _, o := range watched {
			if err := polls.Release(tx, polls.Args{Service: o.Service, Subscription: o.Subscription}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("deleting a workflow: %w", err)
	}
	return nil
}
