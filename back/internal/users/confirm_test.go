package users_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/users"
)

// confirmationJob is a send-confirmation job of the queue, as the worker reads it.
type confirmationJob struct {
	UserID   uuid.UUID
	Language string
}

// confirmationJobs returns the send-confirmation jobs in the queue, oldest first.
func confirmationJobs(t *testing.T, db *gorm.DB) []confirmationJob {
	t.Helper()
	var jobs []confirmationJob
	err := db.Raw(`SELECT (args->>'user_id')::uuid AS user_id, args->>'language' AS language
		FROM river_job WHERE kind = 'send-confirmation' ORDER BY id`).Scan(&jobs).Error
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

// issued signs bob up and draws the token of his link, as the worker does.
func issued(t *testing.T) (*users.Store, *gorm.DB, users.User, users.Confirmation) {
	t.Helper()
	store, db := newStore(t)
	u := signUp(t, store, db, false)
	c, err := store.IssueConfirmation(t.Context(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return store, db, u, c
}

func confirmed(t *testing.T, db *gorm.DB, id uuid.UUID) bool {
	t.Helper()
	var yes bool
	if err := db.Raw("SELECT confirmed_at IS NOT NULL FROM users WHERE id = ?", id).Row().Scan(&yes); err != nil {
		t.Fatal(err)
	}
	return yes
}

func TestSignUpQueuesTheConfirmationEmailInTheLanguageAsked(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	u, err := store.SignUp(t.Context(), "bob", "bob@example.com", "password1", users.French)
	if err != nil {
		t.Fatal(err)
	}
	if got := confirmationJobs(t, db); len(got) != 1 || got[0] != (confirmationJob{u.ID, "fr"}) {
		t.Errorf("jobs = %+v, want one for bob in fr", got)
	}
}

func TestSignUpQueuesNothingWhenItStoresNoAccount(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	signUp(t, store, db, false)
	if _, err := store.SignUp(t.Context(), "bob", "other@example.com", "password1", users.English); !errors.Is(err, users.ErrUsernameTaken) {
		t.Fatalf("SignUp() error = %v, want ErrUsernameTaken", err)
	}
	if got := confirmationJobs(t, db); len(got) != 1 {
		t.Errorf("%d jobs, want only the one of the first sign-up", len(got))
	}
}

func TestALinkConfirmsTheAccountOnceAndStoresOnlyTheHashOfItsToken(t *testing.T) {
	t.Parallel()
	store, db, u, c := issued(t)
	if c.Email != "bob@example.com" || c.Username != "bob" || len(c.Token) < 26 {
		t.Fatalf("IssueConfirmation() = %+v, want a token of at least 26 characters for bob@example.com", c)
	}
	var hash []byte
	if err := db.Raw("SELECT token_hash FROM account_confirmations WHERE user_id = ?", u.ID).Row().Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if len(hash) != 32 || bytes.Contains(hash, []byte(c.Token)) {
		t.Errorf("token_hash = %x, want a SHA-256 that does not hold the token", hash)
	}

	store.RequireConfirmation = true
	if _, err := store.LogIn(t.Context(), "bob", "correct horse"); !errors.Is(err, users.ErrUnconfirmed) {
		t.Fatalf("LogIn() before confirming = %v, want ErrUnconfirmed", err)
	}
	if err := store.Confirm(t.Context(), c.Token); err != nil {
		t.Fatalf("Confirm() = %v, want nil", err)
	}
	if !confirmed(t, db, u.ID) {
		t.Error("confirmed_at is NULL after Confirm, want set")
	}
	if _, err := store.LogIn(t.Context(), "bob", "correct horse"); err != nil {
		t.Errorf("LogIn() after confirming = %v, want nil", err)
	}
	if err := store.Confirm(t.Context(), c.Token); !errors.Is(err, users.ErrNoConfirmation) {
		t.Errorf("Confirm() a second time = %v, want ErrNoConfirmation", err)
	}
}

func TestALinkWorksFifteenMinutesAndNotASecondLater(t *testing.T) {
	t.Parallel()
	_, db, u, _ := issued(t)
	var seconds float64
	err := db.Raw("SELECT extract(epoch FROM expires_at - now()) FROM account_confirmations WHERE user_id = ?", u.ID).
		Scan(&seconds).Error
	if err != nil {
		t.Fatal(err)
	}
	lifetime := time.Duration(seconds * float64(time.Second))
	if lifetime > 15*time.Minute || lifetime < 15*time.Minute-10*time.Second {
		t.Errorf("the link expires in %v, want 15 min (less the few seconds of the test)", lifetime)
	}

	for _, tt := range []struct {
		name    string
		expires string
		want    error
	}{
		// Confirm compares with the database's clock, which wrote the
		// expiry: one second left still works, one second late does not.
		{"one second past it", "now() - interval '1 second'", users.ErrNoConfirmation},
		{"one second before it", "now() + interval '1 second'", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store, db, u, c := issued(t)
			if err := db.Exec("UPDATE account_confirmations SET expires_at = "+tt.expires+" WHERE user_id = ?", u.ID).Error; err != nil {
				t.Fatal(err)
			}
			if err := store.Confirm(t.Context(), c.Token); !errors.Is(err, tt.want) {
				t.Fatalf("Confirm() = %v, want %v", err, tt.want)
			}
			if got := confirmed(t, db, u.ID); got != (tt.want == nil) {
				t.Errorf("confirmed = %v, want %v", got, tt.want == nil)
			}
		})
	}
}

func TestANewLinkMakesTheEarlierOnesStopWorking(t *testing.T) {
	t.Parallel()
	store, _, u, first := issued(t)
	second, err := store.IssueConfirmation(t.Context(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Confirm(t.Context(), first.Token); !errors.Is(err, users.ErrNoConfirmation) {
		t.Errorf("Confirm(first) = %v, want ErrNoConfirmation", err)
	}
	if err := store.Confirm(t.Context(), second.Token); err != nil {
		t.Errorf("Confirm(second) = %v, want nil", err)
	}
}

func TestConfirmRefusesATokenThatNamesNoLink(t *testing.T) {
	t.Parallel()
	store, db, u, c := issued(t)
	for _, token := range []string{"", "UNKNOWNTOKEN", strings.ToLower(c.Token), c.Token + "A", strings.Repeat("A", 65), "\x00"} {
		if err := store.Confirm(t.Context(), token); !errors.Is(err, users.ErrNoConfirmation) {
			t.Errorf("Confirm(%q) = %v, want ErrNoConfirmation", token, err)
		}
	}
	if confirmed(t, db, u.ID) {
		t.Error("confirmed_at is set, want NULL")
	}
}

func TestTwoConfirmationsWithTheSameTokenAtOnceConfirmOnce(t *testing.T) {
	t.Parallel()
	store, _, _, c := issued(t)
	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { errs[i] = store.Confirm(t.Context(), c.Token) })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, users.ErrNoConfirmation):
			t.Errorf("Confirm() = %v, want nil or ErrNoConfirmation", err)
		}
	}
	if ok != 1 {
		t.Errorf("%d confirmations succeeded, want 1", ok)
	}
}

func TestIssueConfirmationRefusesAConfirmedOrUnknownAccount(t *testing.T) {
	t.Parallel()
	store, db, u, c := issued(t)
	if err := store.Confirm(t.Context(), c.Token); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{u.ID, uuid.New()} {
		if _, err := store.IssueConfirmation(t.Context(), id); !errors.Is(err, users.ErrNothingToConfirm) {
			t.Errorf("IssueConfirmation(%s) = %v, want ErrNothingToConfirm", id, err)
		}
	}
	// A confirmed account that asked for a link before its confirmation is
	// not sent one either.
	if err := db.Exec("INSERT INTO account_confirmations (user_id, requested_at) VALUES (?, now())", u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.IssueConfirmation(t.Context(), u.ID); !errors.Is(err, users.ErrNothingToConfirm) {
		t.Errorf("IssueConfirmation() of a confirmed account = %v, want ErrNothingToConfirm", err)
	}
}

func TestANewLinkIsQueuedOnlyForAnUnconfirmedAccountAMinuteAfterTheLast(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		email     string
		lastAsked string // how long ago the account last asked, in SQL
		confirmed bool
		wantLang  users.Language // of the job queued after the sign-up's, if any
	}{
		{name: "59 s after the last", email: "bob@example.com", lastAsked: "59 seconds"},
		{name: "61 s after the last", email: "bob@example.com", lastAsked: "61 seconds", wantLang: users.French},
		{name: "in another case with spaces", email: "  BOB@Example.com ", lastAsked: "61 seconds", wantLang: users.French},
		{name: "an unknown account", email: "alice@example.com", lastAsked: "61 seconds"},
		{name: "a confirmed account", email: "bob@example.com", lastAsked: "61 seconds", confirmed: true},
		{name: "not an address", email: "bob@example.com\x00", lastAsked: "61 seconds"},
		{name: "longer than an address", email: strings.Repeat("b", 250) + "@example.com", lastAsked: "61 seconds"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store, db := newStore(t)
			u := signUp(t, store, db, tt.confirmed)
			if err := db.Exec("UPDATE account_confirmations SET requested_at = now() - interval '" + tt.lastAsked + "'").Error; err != nil {
				t.Fatal(err)
			}
			if err := store.RequestConfirmation(t.Context(), tt.email, users.French); err != nil {
				t.Fatalf("RequestConfirmation() = %v, want nil", err)
			}
			want := []confirmationJob{{u.ID, "en"}}
			if tt.wantLang != "" {
				want = append(want, confirmationJob{u.ID, string(tt.wantLang)})
			}
			if got := confirmationJobs(t, db); !slices.Equal(got, want) {
				t.Errorf("jobs = %+v, want %+v", got, want)
			}
		})
	}
}

func TestLanguageOfPicksFrenchOnlyWhenItMatchesBest(t *testing.T) {
	t.Parallel()
	for header, want := range map[string]users.Language{
		"":                         users.English,
		"fr":                       users.French,
		"fr-CA":                    users.French,
		"fr-FR,fr;q=0.9,en;q=0.8":  users.French,
		"en-US,en;q=0.9,fr;q=0.8":  users.English,
		"en;q=0.5, fr;q=0.9":       users.French,
		"de-DE":                    users.English,
		"not;a=language header,,,": users.English,
	} {
		if got := users.LanguageOf(header); got != want {
			t.Errorf("LanguageOf(%q) = %q, want %q", header, got, want)
		}
	}
}
