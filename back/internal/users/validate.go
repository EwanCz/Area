package users

import (
	"net/mail"
	"regexp"
	"unicode/utf8"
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
	if utf8.RuneCountInString(email) > 254 {
		return &ValidationError{"email", "must be at most 254 characters"}
	}
	// mail.ParseAddress also accepts a display name ("Bob <bob@example.com>"),
	// angle brackets and comments without an error; comparing what it parsed
	// with the input refuses them. It refuses U+0000 anywhere in an address.
	if addr, err := mail.ParseAddress(email); err != nil || addr.Name != "" || addr.Address != email {
		return &ValidationError{"email", "must be one email address, such as name@example.com"}
	}
	if n := utf8.RuneCountInString(password); n < 8 || n > 64 {
		return &ValidationError{"password", "must be 8 to 64 characters"}
	}
	return nil
}
