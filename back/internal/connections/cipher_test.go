package connections_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

func key(b string, n int) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte(b), n))
}

func testCipher(t *testing.T) *connections.Cipher {
	t.Helper()
	c, err := connections.NewCipher(dbtest.TokenKey)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewCipherAcceptsOnlyAKeyOf32BytesInBase64(t *testing.T) {
	t.Parallel()
	for name, k := range map[string]string{
		"empty": "", "31 bytes": key("s", 31), "33 bytes": key("s", 33), "16 bytes": key("s", 16),
		"not base64": strings.Repeat("!", 44), "32 characters": strings.Repeat("s", 32),
	} {
		c, err := connections.NewCipher(k)
		if c != nil || err == nil {
			t.Errorf("%s: NewCipher() = %v, %v; want an error", name, c, err)
		} else if k != "" && strings.Contains(err.Error(), k) {
			t.Errorf("%s: the error holds the key: %v", name, err)
		}
	}
	if _, err := connections.NewCipher(key("s", 32)); err != nil {
		t.Errorf("32 bytes: %v", err)
	}
}

// What someone who reads the database sees, after a connection and a refresh.
func TestTheTableHoldsNoTokenInClear(t *testing.T) {
	t.Parallel()
	_, db, bob, eve := newStore(t)
	rows := func() string {
		t.Helper()
		var all string
		if err := db.Raw("SELECT string_agg(c::text, E'\n') FROM connections c").Scan(&all).Error; err != nil {
			t.Fatal(err)
		}
		for _, clear := range []string{"access-old", "refresh-old", "access-new", "refresh-new"} {
			if strings.Contains(all, clear) || strings.Contains(all, base64.StdEncoding.EncodeToString([]byte(clear))) {
				t.Errorf("the table holds %s:\n%s", clear, all)
			}
		}
		return all
	}
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "")
	connectExpiring(t, db, eve, -time.Hour, "refresh-old", "")
	before := rows()
	var distinct int
	if err := db.Raw("SELECT count(DISTINCT access_token) FROM connections").Scan(&distinct).Error; err != nil || distinct != 2 {
		t.Errorf("%d distinct values for the same token of two users (%v), want 2", distinct, err)
	}
	p := newProvider(t, answers(200, newTokens))
	if _, err := p.tokens(t, db).Token(t.Context(), bob, "github"); err != nil {
		t.Fatal(err)
	}
	if rows() == before {
		t.Error("the refresh saved nothing")
	}
}

// A token copied to another row, another column or under another key is
// refused, without breaking the connection: the key may come back.
func TestATokenOpensOnlyInItsPlaceAndWithItsKey(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"the row of another user": "UPDATE connections SET access_token = (SELECT access_token FROM connections WHERE user_id = @eve) WHERE user_id = @bob",
		"another column":          "UPDATE connections SET access_token = refresh_token WHERE user_id = @bob",
		"cut short":               "UPDATE connections SET access_token = left(access_token, 8) WHERE user_id = @bob",
		"in clear":                "UPDATE connections SET access_token = 'access-old' WHERE user_id = @bob",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store, db, bob, eve := newStore(t)
			connectExpiring(t, db, bob, time.Hour, "refresh-old", "")
			connectExpiring(t, db, eve, time.Hour, "refresh-old", "")
			if err := db.Exec(change, map[string]any{"bob": bob, "eve": eve}).Error; err != nil {
				t.Fatal(err)
			}
			got, err := connections.NewTokens(store, nil, httpclient.New(httpclient.Defaults)).Token(t.Context(), bob, "github")
			if got != "" || err == nil || errors.Is(err, connections.ErrBlocked) || strings.Contains(err.Error(), "access-old") {
				t.Errorf("Token() = %q, %v; want an error that is not ErrBlocked", got, err)
			}
		})
	}
	t.Run("another key", func(t *testing.T) {
		t.Parallel()
		store, db, bob, _ := newStore(t)
		connectExpiring(t, db, bob, time.Hour, "refresh-old", "")
		other, err := connections.NewCipher(key("o", 32))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := connections.NewTokens(connections.NewStore(db, other), nil, httpclient.New(httpclient.Defaults)).Token(t.Context(), bob, "github"); got != "" || err == nil || errors.Is(err, connections.ErrBlocked) {
			t.Errorf("Token() = %q, %v; want an error that is not ErrBlocked", got, err)
		}
		if got, err := connections.NewTokens(store, nil, httpclient.New(httpclient.Defaults)).Token(t.Context(), bob, "github"); got != "access-old" || err != nil {
			t.Errorf("with the right key again, Token() = %q, %v; want access-old", got, err)
		}
	})
}

// Not parallel: it replaces the default logger.
func TestDeletingAConnectionThatCannotBeDecryptedStillDeletesIt(t *testing.T) {
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(before)
	_, db, bob, _ := newStore(t)
	connectExpiring(t, db, bob, time.Hour, "refresh-old", "")
	other, err := connections.NewCipher(key("o", 32))
	if err != nil {
		t.Fatal(err)
	}
	store := connections.NewStore(db, other)
	if gone, err := store.Delete(t.Context(), bob, "github"); gone != nil || err != nil {
		t.Errorf("Delete() = %+v, %v; want nothing to revoke", gone, err)
	}
	if got := services(t, store, bob); len(got) != 0 {
		t.Errorf("bob still has %v", got)
	}
	if !strings.Contains(logs.String(), "token not revoked") {
		t.Errorf("logs = %q, want the token that is not revoked", logs.String())
	}
}

func TestSavingAConnectionAgainReplacesItsTokensAndRepairsIt(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	connectExpiring(t, db, bob, -time.Hour, "refresh-old", "read")
	connectExpiring(t, db, eve, -time.Hour, "refresh-eve", "read")
	if err := db.Exec("UPDATE connections SET broken_reason = 'connection.expired'").Error; err != nil {
		t.Fatal(err)
	}
	// The new connection gives neither a refresh token nor an expiry.
	if _, err := store.Save(t.Context(), connections.Connection{UserID: bob, Service: "github", AccessToken: "access-new", Scopes: "write"}); err != nil {
		t.Fatal(err)
	}
	c := stored(t, db, bob)
	if c.AccessToken != "access-new" || c.RefreshToken != nil || c.ExpiresAt != nil || c.Scopes != "write" || c.BrokenReason != nil {
		t.Errorf("saved %q, %s, %v, scopes %q, broken %s", c.AccessToken, text(c.RefreshToken), c.ExpiresAt, c.Scopes, text(c.BrokenReason))
	}
	if c := stored(t, db, eve); c.AccessToken != "access-old" || c.BrokenReason == nil {
		t.Errorf("eve's connection changed: %q, broken %s", c.AccessToken, text(c.BrokenReason))
	}
}
