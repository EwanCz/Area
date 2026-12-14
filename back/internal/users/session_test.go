package users_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/users"
	"gorm.io/gorm"
)

// signUp creates the account bob, with the password "correct horse", confirmed
// or not. The confirmation route belongs to another issue: the test sets the
// column it will set.
func signUp(t *testing.T, store *users.Store, db *gorm.DB, confirmed bool) users.User {
	t.Helper()
	u, err := store.SignUp(t.Context(), "bob", "bob@example.com", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if confirmed {
		if err := db.Exec("UPDATE users SET confirmed_at = now() WHERE id = ?", u.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	return u
}

func logIn(t *testing.T, store *users.Store) string {
	t.Helper()
	login, err := store.LogIn(t.Context(), "bob", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	return login.Token
}

func TestLogInOpensASessionOfSevenDaysStoringOnlyTheTokenHash(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	u := signUp(t, store, db, true)

	before := time.Now()
	login, err := store.LogIn(t.Context(), " BOB ", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if login.User.ID != u.ID || login.Token == "" {
		t.Fatalf("LogIn() = %+v, want bob's account and a token", login)
	}
	if want := before.Add(7 * 24 * time.Hour); login.ExpiresAt.Before(want) || login.ExpiresAt.After(want.Add(time.Minute)) {
		t.Errorf("ExpiresAt = %v, want 7 days after %v", login.ExpiresAt, before)
	}

	var hashes [][]byte
	if err := db.Raw("SELECT token_hash FROM sessions WHERE user_id = ?", u.ID).Scan(&hashes).Error; err != nil {
		t.Fatal(err)
	}
	if len(hashes) != 1 || bytes.Contains(hashes[0], []byte(login.Token)) {
		t.Errorf("sessions of bob = %q, want one row that does not hold the token %q", hashes, login.Token)
	}
	var sevenDays bool
	err = db.Raw("SELECT expires_at - created_at = interval '7 days' FROM sessions WHERE user_id = ?", u.ID).
		Scan(&sevenDays).Error
	if err != nil || !sevenDays {
		t.Errorf("expires_at - created_at is 7 days: %v, %v; want true", sevenDays, err)
	}
	if got, err := store.Authenticate(t.Context(), login.Token); err != nil || got.ID != u.ID {
		t.Errorf("Authenticate() = %v, %v; want bob", got.ID, err)
	}
}

func TestLogInAnswersTheSameForAnUnknownUsernameAndAWrongPassword(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	signUp(t, store, db, true)

	for _, tt := range []struct{ username, password string }{
		{"alice", "correct horse"},
		{"bob", "wrong horse"},
	} {
		if _, err := store.LogIn(t.Context(), tt.username, tt.password); !errors.Is(err, users.ErrInvalidCredentials) {
			t.Errorf("LogIn(%q, %q) error = %v, want ErrInvalidCredentials", tt.username, tt.password, err)
		}
	}
}

// An unconfirmed account is told so only to who knows its password.
func TestLogInRefusesAnUnconfirmedAccountOnlyAfterTheRightPassword(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	store.RequireConfirmation = true
	signUp(t, store, db, false)

	if _, err := store.LogIn(t.Context(), "bob", "correct horse"); !errors.Is(err, users.ErrUnconfirmed) {
		t.Errorf("right password: error = %v, want ErrUnconfirmed", err)
	}
	if _, err := store.LogIn(t.Context(), "bob", "wrong horse"); !errors.Is(err, users.ErrInvalidCredentials) {
		t.Errorf("wrong password: error = %v, want ErrInvalidCredentials", err)
	}
	var n int64
	if err := db.Table("sessions").Count(&n).Error; err != nil || n != 0 {
		t.Errorf("sessions = %d, %v; want none", n, err)
	}
}

// Until accounts can be confirmed by email, a Store lets them in unconfirmed.
func TestLogInOpensASessionForAnUnconfirmedAccountUnlessConfirmationIsRequired(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	u := signUp(t, store, db, false)

	login, err := store.LogIn(t.Context(), "bob", "correct horse")
	if err != nil {
		t.Fatalf("LogIn() error = %v, want a session", err)
	}
	if login.User.ID != u.ID || login.User.Confirmed() {
		t.Errorf("LogIn() user = %+v, want bob, still unconfirmed", login.User)
	}
	if _, err := store.Authenticate(t.Context(), login.Token); err != nil {
		t.Errorf("Authenticate() error = %v, want bob's session", err)
	}
}

func TestAuthenticateRefusesAnUnknownAnExpiredOrAnEndedSession(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	signUp(t, store, db, true)

	if _, err := store.Authenticate(t.Context(), "not a token"); !errors.Is(err, users.ErrNoSession) {
		t.Errorf("unknown token: error = %v, want ErrNoSession", err)
	}

	expired := logIn(t, store)
	err := db.Exec("UPDATE sessions SET expires_at = now() - interval '1 second'").Error
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authenticate(t.Context(), expired); !errors.Is(err, users.ErrNoSession) {
		t.Errorf("expired token: error = %v, want ErrNoSession", err)
	}

	ended := logIn(t, store)
	if err := store.LogOut(t.Context(), ended); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authenticate(t.Context(), ended); !errors.Is(err, users.ErrNoSession) {
		t.Errorf("token after LogOut: error = %v, want ErrNoSession", err)
	}
	if err := store.LogOut(t.Context(), ended); err != nil {
		t.Errorf("second LogOut: error = %v, want nil", err)
	}
}

func TestLogInRemovesTheExpiredSessionsOnly(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	signUp(t, store, db, true)
	logIn(t, store)
	logIn(t, store)
	if err := db.Exec("UPDATE sessions SET expires_at = now() - interval '1 second'").Error; err != nil {
		t.Fatal(err)
	}
	live := logIn(t, store)
	last := logIn(t, store)

	var n int64
	if err := db.Table("sessions").Count(&n).Error; err != nil || n != 2 {
		t.Errorf("sessions = %d, %v; want the 2 live ones", n, err)
	}
	for _, token := range []string{live, last} {
		if _, err := store.Authenticate(t.Context(), token); err != nil {
			t.Errorf("live session: %v", err)
		}
	}
}

func TestDeletingAUserEndsItsSessions(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	u := signUp(t, store, db, true)
	token := logIn(t, store)
	if err := db.Exec("DELETE FROM users WHERE id = ?", u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authenticate(t.Context(), token); !errors.Is(err, users.ErrNoSession) {
		t.Errorf("Authenticate() error = %v, want ErrNoSession", err)
	}
}
