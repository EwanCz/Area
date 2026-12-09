package users

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

var (
	// ErrUsernameTaken is returned when another account has the username,
	// whatever its case.
	ErrUsernameTaken = errors.New("username already taken")
	// ErrEmailTaken is returned when another account has the email, whatever
	// its case.
	ErrEmailTaken = errors.New("email already taken")
)

// uniqueViolation is the SQLSTATE PostgreSQL answers when a unique index
// refuses a row.
const uniqueViolation = "23505"

// Store reads and writes the tables users and sessions.
type Store struct {
	db *gorm.DB
	// RequireConfirmation makes LogIn refuse an account its user has not
	// confirmed. It is off until a user can confirm an account by email.
	RequireConfirmation bool
}

// NewStore returns a Store on db, a database the migrations were applied to.
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// SignUp creates an unconfirmed account. It removes the spaces around the
// username and the email, never around the password, and returns a
// *ValidationError for a field that breaks its rule, ErrUsernameTaken or
// ErrEmailTaken.
func (s *Store) SignUp(ctx context.Context, username, email, password string) (User, error) {
	username, email = strings.TrimSpace(username), strings.TrimSpace(email)
	if err := validateSignUp(username, email, password); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}
	u := User{Username: username, Email: email, PasswordHash: hash}
	if err := s.Create(ctx, &u); err != nil {
		return User{}, err
	}
	return u, nil
}

// Create inserts u as it is and fills in its ID and timestamps. The unique
// indexes of the table, not a read before the insert, decide whether its
// username or email is taken, so two sign-ups racing for the same name cannot
// both pass: the second gets ErrUsernameTaken or ErrEmailTaken.
func (s *Store) Create(ctx context.Context, u *User) error {
	err := s.db.WithContext(ctx).Create(u).Error
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		switch pgErr.ConstraintName {
		case "users_username_key":
			return ErrUsernameTaken
		case "users_email_key":
			return ErrEmailTaken
		}
	}
	if err != nil {
		return fmt.Errorf("creating a user: %w", err)
	}
	return nil
}
