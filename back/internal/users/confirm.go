package users

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

const (
	// ConfirmationLifetime is how long the link of a confirmation email works
	// after the email is written.
	ConfirmationLifetime = 15 * time.Minute
	// confirmationSpacing is the least time between two links asked for the
	// same account: a request sooner sends nothing, so nobody can make the
	// server send an inbox more than one email a minute.
	confirmationSpacing = time.Minute
	// confirmationAttempts is how often the email of a link is tried. River
	// waits about 1, 16, 81 and 256 s after the failures (n⁴ seconds, ±10 %),
	// so the fifth and last attempt starts about 6 min after the first, plus
	// the time the failed attempts took: an email that leaves at all leaves
	// well within what a user waits for.
	confirmationAttempts = 5
)

var (
	// ErrNoConfirmation is returned for a token that names no pending
	// confirmation: unknown, already used, expired, or replaced by a newer
	// link. The four are not told apart.
	ErrNoConfirmation = errors.New("no pending confirmation for this token")
	// ErrNothingToConfirm is returned when the account is gone, already
	// confirmed, or asked for no link.
	ErrNothingToConfirm = errors.New("the account waits for no confirmation")
)

// ConfirmationArgs is the job that writes and sends the confirmation email of
// an account. It holds no token: the worker draws it, so the token is never
// stored, not even in the queue.
type ConfirmationArgs struct {
	UserID   uuid.UUID `json:"user_id"`
	Language Language  `json:"language"`
}

// Kind names the job in the queue.
func (ConfirmationArgs) Kind() string { return "send-confirmation" }

// InsertOpts gives the job confirmationAttempts attempts.
func (ConfirmationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: confirmationAttempts}
}

// requestConfirmation records in tx that the account userID asked for a link
// now, unless it did less than confirmationSpacing ago, and then queues the
// job that sends it.
func (s *Store) requestConfirmation(ctx context.Context, tx *gorm.DB, userID uuid.UUID, lang Language) error {
	res := tx.Exec(`INSERT INTO account_confirmations (user_id, requested_at) VALUES (?, now())
		ON CONFLICT (user_id) DO UPDATE SET requested_at = excluded.requested_at
		WHERE account_confirmations.requested_at <= now() - make_interval(secs => ?)`,
		userID, confirmationSpacing.Seconds())
	if res.Error != nil {
		return fmt.Errorf("recording the request for a link: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil
	}
	return s.queue.InsertTx(ctx, tx, ConfirmationArgs{UserID: userID, Language: lang})
}

// RequestConfirmation queues a new confirmation email for the unconfirmed
// account of email, whatever its case. It does nothing, without an error, for
// an address that is not one, an unknown or confirmed account, or one that
// asked for a link less than confirmationSpacing ago: its caller answers the
// same in every case.
func (s *Store) RequestConfirmation(ctx context.Context, email string, lang Language) error {
	email = strings.TrimSpace(email)
	if checkEmail(email) != nil {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u User
		err := tx.Where("lower(email) = lower(?) AND confirmed_at IS NULL", email).Take(&u).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("finding the account: %w", err)
		}
		return s.requestConfirmation(ctx, tx, u.ID, lang)
	})
}

// Confirmation is a link IssueConfirmation wrote, and whom it goes to.
type Confirmation struct {
	Token     string
	Username  string
	Email     string
	ExpiresAt time.Time
}

// IssueConfirmation draws the token of a new link for the account userID,
// which makes its earlier links stop working, and returns it with the address
// it goes to. The link works for ConfirmationLifetime from now. It returns
// ErrNothingToConfirm when the account is gone, confirmed, or asked for no
// link.
func (s *Store) IssueConfirmation(ctx context.Context, userID uuid.UUID) (Confirmation, error) {
	token := rand.Text()
	var c Confirmation
	// The database's clock writes the expiry, and Confirm reads it, so the
	// clock of this process never meets it.
	res := s.db.WithContext(ctx).Raw(`UPDATE account_confirmations c
		SET token_hash = ?, expires_at = now() + make_interval(secs => ?)
		FROM users u
		WHERE c.user_id = ? AND u.id = c.user_id AND u.confirmed_at IS NULL
		RETURNING u.username, u.email, c.expires_at`,
		hashToken(token), ConfirmationLifetime.Seconds(), userID).Scan(&c)
	if res.Error != nil {
		return Confirmation{}, fmt.Errorf("writing the token of the link: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return Confirmation{}, ErrNothingToConfirm
	}
	c.Token = token
	return c, nil
}

// Confirm confirms the account the token of a link names, and consumes the
// token, in one statement: two requests with the same token cannot both
// confirm. It returns ErrNoConfirmation for a token that names no pending
// confirmation.
func (s *Store) Confirm(ctx context.Context, token string) error {
	var confirmed []uuid.UUID
	err := s.db.WithContext(ctx).Raw(`WITH used AS (
			DELETE FROM account_confirmations
			WHERE token_hash = ? AND expires_at > now()
			RETURNING user_id)
		UPDATE users SET confirmed_at = coalesce(confirmed_at, now()), updated_at = now()
		FROM used WHERE users.id = used.user_id
		RETURNING users.id`, hashToken(token)).Scan(&confirmed).Error
	if err != nil {
		return fmt.Errorf("confirming the account: %w", err)
	}
	if len(confirmed) == 0 {
		return ErrNoConfirmation
	}
	return nil
}
