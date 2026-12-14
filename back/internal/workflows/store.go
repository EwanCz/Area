package workflows

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

// Replace sets the name and the definition of the workflow id of the user
// userID, and returns it as stored, or ErrNotFound.
func (s *Store) Replace(ctx context.Context, userID, id uuid.UUID, name string, d Definition) (Workflow, error) {
	return s.update(ctx, userID, id, Workflow{Name: name, Definition: d}, "Name", "Definition")
}

// SetEnabled enables or disables the workflow id of the user userID, and
// returns it as stored, or ErrNotFound.
func (s *Store) SetEnabled(ctx context.Context, userID, id uuid.UUID, enabled bool) (Workflow, error) {
	return s.update(ctx, userID, id, Workflow{Enabled: enabled}, "Enabled")
}

// update writes the fields of w named by fields, and updated_at, to the
// workflow id of the user userID, in one statement that returns the row.
func (s *Store) update(ctx context.Context, userID, id uuid.UUID, w Workflow, fields ...string) (Workflow, error) {
	var got Workflow
	res := s.db.WithContext(ctx).Model(&got).Clauses(clause.Returning{}).
		Where("id = ? AND user_id = ?", id, userID).Select(fields).Updates(w)
	if res.Error != nil {
		return Workflow{}, fmt.Errorf("updating a workflow: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return Workflow{}, ErrNotFound
	}
	return got, nil
}

// Delete deletes the workflow id of the user userID. A workflow that does
// not exist or belongs to another user is not an error: the user has no
// such workflow afterwards either way.
func (s *Store) Delete(ctx context.Context, userID, id uuid.UUID) error {
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Workflow{}).Error; err != nil {
		return fmt.Errorf("deleting a workflow: %w", err)
	}
	return nil
}
