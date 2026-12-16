package users

import (
	"regexp"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/mail"
)

// usernamePattern is 3 to 32 ASCII characters, so its length in bytes is its
// length in characters, which the table checks.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

// ValidationError is a sign-up field that breaks its rule.
type ValidationError struct {
	Field string // "username", "email" or "password"
	Rule  string // the rule, in English, never the value sent
}

func (e *ValidationError) Error() string { return e.Field + " " + e.Rule }

// validateSignUp checks each field of a sign-up against its rule; the spaces
// around the username and the email are already removed.
func validateSignUp(username, email, password string) error {
	if !usernamePattern.MatchString(username) {
		return &ValidationError{"username", "must be 3 to 32 characters among A-Z, a-z, 0-9, _, . and -"}
	}
	if err := checkEmail(email); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(password); n < 8 || n > 64 {
		return &ValidationError{"password", "must be 8 to 64 characters"}
	}
	return nil
}

// checkEmail checks email, whose surrounding spaces are already removed,
// against the rule of the field.
func checkEmail(email string) error {
	if utf8.RuneCountInString(email) > 254 {
		return &ValidationError{"email", "must be at most 254 characters"}
	}
	if !mail.IsAddress(email) {
		return &ValidationError{"email", "must be one email address, such as name@example.com"}
	}
	return nil
}
