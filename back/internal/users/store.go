package users

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/queue"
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

// Store reads and writes the tables users, sessions and
// account_confirmations, and queues the confirmation emails.
type Store struct {
	db    *gorm.DB
	queue *queue.Inserter
	// RequireConfirmation makes LogIn refuse an account its user has not
	// confirmed.
	RequireConfirmation bool
}

// NewStore returns a Store on db, a database the migrations were applied to.
func NewStore(db *gorm.DB) (*Store, error) {
	q, err := queue.NewInserter(db)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, queue: q}, nil
}

// SignUp creates an unconfirmed account and queues its confirmation email,
// written in lang, in one transaction. It removes the spaces around the
// username and the email, never around the password, and returns a
// *ValidationError for a field that breaks its rule, ErrUsernameTaken or
// ErrEmailTaken.
func (s *Store) SignUp(ctx context.Context, username, email, password string, lang Language) (User, error) {
	username, email = strings.TrimSpace(username), strings.TrimSpace(email)
	if err := validateSignUp(username, email, password); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}
	u := User{Username: username, Email: email, PasswordHash: hash}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := create(tx, &u); err != nil {
			return err
		}
		return s.requestConfirmation(ctx, tx, u.ID, lang)
	})
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// Create inserts u as it is and fills in its ID and timestamps. The unique
// indexes of the table, not a read before the insert, decide whether its
// username or email is taken, so two sign-ups racing for the same name cannot
// both pass: the second gets ErrUsernameTaken or ErrEmailTaken.
func (s *Store) Create(ctx context.Context, u *User) error {
	return create(s.db.WithContext(ctx), u)
}

func create(db *gorm.DB, u *User) error {
	err := db.Create(u).Error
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
