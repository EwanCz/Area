package connections

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store reads and writes the table connections.
type Store struct{ db *gorm.DB }

// NewStore returns a Store on db, a database the migrations were applied to.
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// List returns the connections of the user userID, sorted by service, without
// their tokens: no reader of a list needs them.
func (s *Store) List(ctx context.Context, userID uuid.UUID) ([]Connection, error) {
	var list []Connection
	if err := s.db.WithContext(ctx).Omit("AccessToken", "RefreshToken").
		Where("user_id = ?", userID).Order("service").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("listing connections: %w", err)
	}
	return list, nil
}

// Delete deletes the connection of the user userID to service and returns it,
// or nil when there was none. It is one statement, so of two simultaneous
// calls only one gets the connection, and only that one revokes its token.
func (s *Store) Delete(ctx context.Context, userID uuid.UUID, service string) (*Connection, error) {
	var gone []Connection
	err := s.db.WithContext(ctx).Clauses(clause.Returning{}).
		Where("user_id = ? AND service = ?", userID, service).Delete(&gone).Error
	if err != nil {
		return nil, fmt.Errorf("deleting a connection: %w", err)
	}
	if len(gone) == 0 {
		return nil, nil
	}
	return &gone[0], nil
}

// Ready returns an error wrapping ErrBlocked, which names each service that
// blocks, unless the user userID has a working connection to every one of
// services.
func (s *Store) Ready(ctx context.Context, userID uuid.UUID, services []string) error {
	if len(services) == 0 {
		return nil
	}
	connected, err := s.List(ctx, userID)
	if err != nil {
		return err
	}
	blocks := Blocks(connected, services)
	if len(blocks) == 0 {
		return nil
	}
	names := make([]string, len(blocks))
	for i, b := range blocks {
		names[i] = b.Service + ": " + string(b.Reason)
	}
	return fmt.Errorf("%w: %s", ErrBlocked, strings.Join(names, ", "))
}
