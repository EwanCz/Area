// Package dbtest gives tests a PostgreSQL database of their own, created next
// to the one named by TEST_DATABASE_URL and dropped when the test ends, so a
// test never writes in a database someone uses. Only tests import it.
package dbtest

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/database/querylog"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/migrations"
)

// Revision is a row of Atlas's table of applied migrations.
type Revision struct {
	Version string
	// Applied statements out of Total: Atlas records a migration that stopped
	// halfway with Applied < Total.
	Applied, Total int
}

// Done is the revision of a migration that ran to its end.
func Done(version string) Revision { return Revision{Version: version, Applied: 1, Total: 1} }

// bookkeeping is the table `atlas migrate apply` creates, with the columns it
// has in Atlas v1.4.0 (read with \d on a database that Atlas had migrated).
const bookkeeping = `
CREATE SCHEMA atlas_schema_revisions;
CREATE TABLE atlas_schema_revisions.atlas_schema_revisions (
	version          varchar     NOT NULL PRIMARY KEY,
	description      varchar     NOT NULL,
	type             bigint      NOT NULL DEFAULT 2,
	applied          bigint      NOT NULL DEFAULT 0,
	total            bigint      NOT NULL DEFAULT 0,
	executed_at      timestamptz NOT NULL,
	execution_time   bigint      NOT NULL,
	error            text,
	error_stmt       text,
	hash             varchar     NOT NULL,
	partial_hashes   jsonb,
	operator_version varchar     NOT NULL
)`

// BaseURL returns TEST_DATABASE_URL, or skips the test when it is not set.
func BaseURL(t testing.TB) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	return base
}

// NewDatabase creates an empty database on the server of baseURL, drops it at
// the end of the test and returns its url.
func NewDatabase(t testing.TB, baseURL string) string {
	t.Helper()
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "area_test_" + hex.EncodeToString(suffix)

	admin := open(t, baseURL)
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatalf("creating the database %s (the user needs CREATEDB): %v", name, err)
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP DATABASE " + name + " WITH (FORCE)").Error; err != nil {
			t.Errorf("dropping the database %s: %v", name, err)
		}
		Close(admin)
	})

	u, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// MigratedLikeThisBuild is Migrated with every migration this build expects
// recorded and its statements run, so the database holds the tables, as the
// migrate service leaves it.
func MigratedLikeThisBuild(t testing.TB, baseURL string) string {
	t.Helper()
	versions, err := migrations.Versions()
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migrations.SQL()
	if err != nil {
		t.Fatal(err)
	}
	revisions := make([]Revision, len(versions))
	for i, v := range versions {
		revisions[i] = Done(v)
	}
	dbURL := Migrated(t, baseURL, revisions...)
	db := open(t, dbURL)
	defer Close(db)
	for _, s := range statements {
		if err := db.Exec(s).Error; err != nil {
			t.Fatalf("applying a migration: %v", err)
		}
	}
	return dbURL
}

// MigratedDB returns a connection to a database of its own that holds every
// migration of this build, closed at the end of the test.
func MigratedDB(t testing.TB) *gorm.DB {
	t.Helper()
	db := open(t, MigratedLikeThisBuild(t, BaseURL(t)))
	t.Cleanup(func() { Close(db) })
	return db
}

// UserStore returns a store of the accounts of db, as the API builds it.
func UserStore(t testing.TB, db *gorm.DB) *users.Store {
	t.Helper()
	store, err := users.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// User stores in db a user named name who cannot log in, for a test of what
// belongs to a user, and returns its id.
func User(t testing.TB, db *gorm.DB, name string) uuid.UUID {
	t.Helper()
	u := users.User{Username: name, Email: name + "@example.com", PasswordHash: "not read by the tests"}
	if err := UserStore(t, db).Create(t.Context(), &u); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// TokenKey is a valid TOKEN_ENCRYPTION_KEY, the one Connections uses.
var TokenKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), 32))

// Connections returns a store of the connections of db.
func Connections(t testing.TB, db *gorm.DB) *connections.Store {
	t.Helper()
	cipher, err := connections.NewCipher(TokenKey)
	if err != nil {
		t.Fatal(err)
	}
	return connections.NewStore(db, cipher)
}

// Migrated creates an empty database that holds Atlas's table of applied
// migrations with the given rows, and returns its url.
func Migrated(t testing.TB, baseURL string, revisions ...Revision) string {
	t.Helper()
	dbURL := NewDatabase(t, baseURL)
	db := open(t, dbURL)
	defer Close(db)

	if err := db.Exec(bookkeeping).Error; err != nil {
		t.Fatalf("creating the bookkeeping table: %v", err)
	}
	for _, r := range revisions {
		err := db.Exec(`INSERT INTO atlas_schema_revisions.atlas_schema_revisions
			(version, description, applied, total, executed_at, execution_time, hash, operator_version)
			VALUES (?, 'test', ?, ?, now(), 0, 'test', 'test')`, r.Version, r.Applied, r.Total).Error
		if err != nil {
			t.Fatalf("recording revision %s: %v", r.Version, err)
		}
	}
	return dbURL
}

func open(t testing.TB, dbURL string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open(dbURL), &gorm.Config{Logger: querylog.New()})
	if err != nil {
		t.Fatalf("connecting to the test database server: %v", err)
	}
	return db
}

// Close closes the connection pool of db; a test that opened db calls it.
func Close(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

// Count returns the number query counts in db, failing t if it cannot.
func Count(t testing.TB, db *gorm.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.Raw(query, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// Users signs up one user per name in db, whose password no test reads, and
// returns their ids in the order of names.
func Users(t testing.TB, db *gorm.DB, names ...string) []uuid.UUID {
	t.Helper()
	store := UserStore(t, db)
	ids := make([]uuid.UUID, len(names))
	for i, name := range names {
		u := users.User{Username: name, Email: name + "@example.com", PasswordHash: "not read by these tests"}
		if err := store.Create(t.Context(), &u); err != nil {
			t.Fatal(err)
		}
		ids[i] = u.ID
	}
	return ids
}
