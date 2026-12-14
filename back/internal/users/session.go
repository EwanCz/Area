package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SessionLifetime is how long a session lasts after the login, whatever the
// activity.
const SessionLifetime = 7 * 24 * time.Hour

var (
	// ErrInvalidCredentials is returned for an unknown username and for a
	// wrong password alike, so the answer does not tell which accounts exist.
	ErrInvalidCredentials = errors.New("unknown username or wrong password")
	// ErrUnconfirmed is returned for the right password of an account its user
	// has not confirmed yet.
	ErrUnconfirmed = errors.New("account not confirmed")
	// ErrNoSession is returned for a token that names no session, or one that
	// expired or was ended.
	ErrNoSession = errors.New("no valid session")
)

type session struct {
	TokenHash []byte // SHA-256 of the token; the token itself is never stored
	UserID    uuid.UUID
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Login is what a successful LogIn hands back to the client.
type Login struct {
	Token     string
	User      User
	ExpiresAt time.Time
}

// dummyHash is checked against when the username is unknown, so that answer
// takes as long as a wrong password and its timing does not reveal the account.
var dummyHash = sync.OnceValues(func() (string, error) {
	return HashPassword("the password of no account")
})

// LogIn checks the password of the account named username, whatever its case,
// and opens a session of SessionLifetime. It returns ErrInvalidCredentials, or,
// when the Store requires it, ErrUnconfirmed once the password is known to be
// right.
func (s *Store) LogIn(ctx context.Context, username, password string) (Login, error) {
	var u User
	err := s.db.WithContext(ctx).Where("lower(username) = lower(?)", strings.TrimSpace(username)).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		hash, err := dummyHash()
		if err != nil {
			return Login{}, err
		}
		if _, err := VerifyPassword(hash, password); err != nil {
			return Login{}, err
		}
		return Login{}, ErrInvalidCredentials
	}
	if err != nil {
		return Login{}, fmt.Errorf("finding the account: %w", err)
	}
	ok, err := VerifyPassword(u.PasswordHash, password)
	switch {
	case err != nil:
		return Login{}, err
	case !ok:
		return Login{}, ErrInvalidCredentials
	case s.RequireConfirmation && !u.Confirmed():
		return Login{}, ErrUnconfirmed
	}

	now := time.Now()
	token := rand.Text()
	row := session{TokenHash: hashToken(token), UserID: u.ID, CreatedAt: now, ExpiresAt: now.Add(SessionLifetime)}
	// The expired sessions of every user go at each login, so the table holds
	// only the live ones without a job of its own.
	if err := s.db.WithContext(ctx).Where("expires_at <= ?", now).Delete(&session{}).Error; err != nil {
		return Login{}, fmt.Errorf("removing the expired sessions: %w", err)
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return Login{}, fmt.Errorf("opening a session: %w", err)
	}
	return Login{Token: token, User: u, ExpiresAt: row.ExpiresAt}, nil
}

// Authenticate returns the user of the live session token names, or
// ErrNoSession.
func (s *Store) Authenticate(ctx context.Context, token string) (User, error) {
	var u User
	err := s.db.WithContext(ctx).
		Joins("JOIN sessions ON sessions.user_id = users.id").
		Where("sessions.token_hash = ? AND sessions.expires_at > ?", hashToken(token), time.Now()).
		Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, fmt.Errorf("reading the session: %w", err)
	}
	return u, nil
}

// LogOut ends the session token names. Ending a session that does not exist,
// or no longer does, succeeds.
func (s *Store) LogOut(ctx context.Context, token string) error {
	if err := s.db.WithContext(ctx).Where("token_hash = ?", hashToken(token)).Delete(&session{}).Error; err != nil {
		return fmt.Errorf("ending the session: %w", err)
	}
	return nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
