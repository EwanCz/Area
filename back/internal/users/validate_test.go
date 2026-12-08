package users

import (
	"errors"
	"strings"
	"testing"
)

const (
	okUser  = "tristan"
	okEmail = "tristan@example.com"
	okPass  = "correct horse"
)

func TestValidateSignUpBounds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                      string
		username, email, password string
		wantField                 string // "" when accepted
	}{
		{"nominal", okUser, okEmail, okPass, ""},

		{"password empty", okUser, okEmail, "", "password"},
		{"password of 7 characters", okUser, okEmail, strings.Repeat("a", 7), "password"},
		{"password of 8 characters", okUser, okEmail, strings.Repeat("a", 8), ""},
		{"password of 64 characters", okUser, okEmail, strings.Repeat("a", 64), ""},
		{"password of 65 characters", okUser, okEmail, strings.Repeat("a", 65), "password"},
		{"password of 64 two-byte characters", okUser, okEmail, strings.Repeat("é", 64), ""},
		{"password of 7 characters padded with spaces to 9", okUser, okEmail, " abcdefg ", ""},

		{"username empty", "", okEmail, okPass, "username"},
		{"username of 2 characters", "ab", okEmail, okPass, "username"},
		{"username of 3 characters", "abc", okEmail, okPass, ""},
		{"username of 32 characters", strings.Repeat("a", 32), okEmail, okPass, ""},
		{"username of 33 characters", strings.Repeat("a", 33), okEmail, okPass, "username"},
		{"username with an inner space", "bo b", okEmail, okPass, "username"},
		{"username with a non-ASCII letter", "andré", okEmail, okPass, "username"},
		{"username with U+0000", "bob\x00", okEmail, okPass, "username"},
		{"username with every allowed symbol", "a_b.c-D9", okEmail, okPass, ""},

		{"email empty", okUser, "", okPass, "email"},
		{"email without @", okUser, "tristan.example.com", okPass, "email"},
		{"email with a display name", okUser, "Tristan <t@example.com>", okPass, "email"},
		{"email in angle brackets", okUser, "<t@example.com>", okPass, "email"},
		{"email with a comment", okUser, "t@example.com (me)", okPass, "email"},
		{"two emails", okUser, "a@example.com, b@example.com", okPass, "email"},
		{"email with U+0000", okUser, "t\x00@example.com", okPass, "email"},
		{"email of 254 characters", okUser, strings.Repeat("a", 64) + "@" + strings.Repeat("b", 189), okPass, ""},
		{"email of 255 characters", okUser, strings.Repeat("a", 64) + "@" + strings.Repeat("b", 190), okPass, "email"},
	}
	for _, c := range cases {
		err := validateSignUp(c.username, c.email, c.password)
		if c.wantField == "" {
			if err != nil {
				t.Errorf("%s: error = %v, want accepted", c.name, err)
			}
			continue
		}
		var v *ValidationError
		if !errors.As(err, &v) || v.Field != c.wantField {
			t.Errorf("%s: error = %v, want a ValidationError on %s", c.name, err, c.wantField)
		}
	}
}

func TestValidationErrorNeverHoldsTheValue(t *testing.T) {
	t.Parallel()
	password := "secret!"
	err := validateSignUp(okUser, okEmail, password)
	if err == nil || strings.Contains(err.Error(), password) {
		t.Errorf("error = %v, want a refusal that does not repeat the password", err)
	}
}
