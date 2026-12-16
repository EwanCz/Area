package connections

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store reads and writes the table connections.
type Store struct {
	db     *gorm.DB
	cipher *Cipher // of the tokens
}

// NewStore returns a Store on db, a database the migrations were applied to,
// that stores the tokens encrypted with cipher.
func NewStore(db *gorm.DB, cipher *Cipher) *Store { return &Store{db: db, cipher: cipher} }

// Save stores c, a connection the user just made, in place of the one they had
// to the same service: what was broken works again. It returns the connection
// it replaced, with its tokens and webhook decrypted, or nil when there was
// none or when it cannot be decrypted (logged): the save must succeed.
func (s *Store) Save(ctx context.Context, c Connection) (*Connection, error) {
	c.BrokenReason = nil
	s.cipher.sealTokens(&c)
	var replaced *Connection
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old []Connection
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND service = ?", c.UserID, c.Service).Find(&old).Error
		if err != nil {
			return err
		}
		if len(old) > 0 {
			replaced = &old[0]
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "service"}},
			DoUpdates: clause.AssignmentColumns([]string{columnAccess, columnRefresh, columnWebhook, "expires_at", "scopes", "broken_reason", "updated_at"}),
		}).Create(&c).Error
	})
	if err != nil {
		return nil, fmt.Errorf("saving a connection: %w", err)
	}
	if replaced != nil {
		if err := s.cipher.openTokens(replaced); err != nil {
			slog.WarnContext(ctx, "replaced connection not returned", "service", c.Service, "user", c.UserID, "err", err)
			return nil, nil
		}
	}
	return replaced, nil
}

// List returns the connections of the user userID, sorted by service, without
// their tokens: no reader of a list needs them.
func (s *Store) List(ctx context.Context, userID uuid.UUID) ([]Connection, error) {
	var list []Connection
	if err := s.db.WithContext(ctx).Omit("AccessToken", "RefreshToken", "Webhook").
		Where("user_id = ?", userID).Order("service").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("listing connections: %w", err)
	}
	return list, nil
}

// Delete deletes the connection of the user userID to service and returns it,
// or nil when there was none. It is one statement, so of two simultaneous
// calls only one gets the connection, and only that one revokes its token. A
// connection whose tokens cannot be decrypted is deleted and logged, and
// nothing is returned: there is no token to revoke.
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
	if err := s.cipher.openTokens(&gone[0]); err != nil {
		slog.WarnContext(ctx, "token not revoked", "service", service, "user", userID, "err", err)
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
