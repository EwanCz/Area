// Package users stores the local accounts: their sign-up, and the password
// hashes later logins are checked against.
package users

import (
	"time"

	"github.com/google/uuid"
)

// User is a local account as stored in the table users.
type User struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	Username     string    // 3 to 32 characters, unique whatever its case
	Email        string    // unique whatever its case
	PasswordHash string    // a PHC string, see HashPassword; never the password
	ConfirmedAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Confirmed tells whether the user confirmed the account.
func (u User) Confirmed() bool { return u.ConfirmedAt != nil }
