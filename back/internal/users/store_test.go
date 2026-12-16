package users_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/users"
	"gorm.io/gorm"
)

// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func newStore(t *testing.T) (*users.Store, *gorm.DB) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	return dbtest.UserStore(t, db), db
}

func TestSignUpStoresAnUnconfirmedAccountAndOnlyTheHash(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	password := "correct horse"
	u, err := store.SignUp(t.Context(), "  Tristan ", "\tTristan@Example.com\n", password, users.English)
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "Tristan" || u.Email != "Tristan@Example.com" || u.Confirmed() || u.CreatedAt.IsZero() {
		t.Errorf("SignUp() = %+v, want Tristan, Tristan@Example.com, unconfirmed, created", u)
	}

	var row struct {
		Username, Email, PasswordHash string
		Confirmed                     bool
	}
	err = db.Raw("SELECT username, email, password_hash, confirmed_at IS NOT NULL AS confirmed FROM users WHERE id = ?", u.ID).
		Scan(&row).Error
	if err != nil {
		t.Fatal(err)
	}
	if row.Username != "Tristan" || row.Email != "Tristan@Example.com" || row.Confirmed {
		t.Errorf("row = %+v, want Tristan, Tristan@Example.com, unconfirmed", row)
	}
	if !strings.HasPrefix(row.PasswordHash, "$argon2id$") || strings.Contains(row.PasswordHash, password) {
		t.Errorf("password_hash = %q, want an argon2id hash that does not hold the password", row.PasswordHash)
	}
}

func TestSignUpRefusesATakenUsernameOrEmailWhateverItsCase(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	if _, err := store.SignUp(t.Context(), "bob", "bob@example.com", "password1", users.English); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, username, email string
		want                  error
	}{
		{"same username", "bob", "other@example.com", users.ErrUsernameTaken},
		{"username in another case", "BOB", "other@example.com", users.ErrUsernameTaken},
		{"email in another case", "alice", "Bob@Example.COM", users.ErrEmailTaken},
	}
	for _, c := range cases {
		if _, err := store.SignUp(t.Context(), c.username, c.email, "password1", users.English); !errors.Is(err, c.want) {
			t.Errorf("%s: SignUp() error = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestSignUpRefusesAnInvalidFieldBeforeStoringAnything(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	var v *users.ValidationError
	if _, err := store.SignUp(t.Context(), "bob", "bob@example.com", "short", users.English); !errors.As(err, &v) || v.Field != "password" {
		t.Fatalf("SignUp() error = %v, want a ValidationError on password", err)
	}
	var n int64
	if err := db.Table("users").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d users stored, want 0", n)
	}
}
