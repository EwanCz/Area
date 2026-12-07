package workflows

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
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
