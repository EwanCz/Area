package database

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/migrations"
)

func TestMissingVersions(t *testing.T) {
	tests := []struct {
		name              string
		expected, applied []string
		want              []string
	}{
		{"nothing expected, nothing applied", nil, nil, nil},
		{"nothing expected, something applied", nil, []string{"1"}, nil},
		{"everything applied", []string{"1", "2"}, []string{"1", "2"}, nil},
		{"the last one is missing", []string{"1", "2"}, []string{"1"}, []string{"2"}},
		{"the first one is missing, the second is not", []string{"1", "2"}, []string{"2"}, []string{"1"}},
		{"nothing applied", []string{"1", "2"}, nil, []string{"1", "2"}},
		{"the database is ahead", []string{"1"}, []string{"1", "2"}, nil},
		{"missing ones keep the order of expected", []string{"3", "1", "2"}, []string{"2"}, []string{"3", "1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := missingVersions(tt.expected, tt.applied); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("missingVersions(%v, %v) = %v, want %v", tt.expected, tt.applied, got, tt.want)
			}
		})
	}
}

// connect opens the database at url the way the back end does.
func connect(t *testing.T, url string) *gorm.DB {
	t.Helper()
	db, err := open(context.Background(), url, quick)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { closePool(db) })
	return db
}

func TestCheckSchemaRefusesADatabaseThatWasNeverMigrated(t *testing.T) {
	url := dbtest.NewDatabase(t, dbtest.BaseURL(t))

	// Even when nothing is expected: the migrate service always leaves the table.
	err := CheckSchema(context.Background(), connect(t, url), nil)
	if err == nil {
		t.Fatal("a database without migration history must be refused")
	}
	// "no migration history", not "reading the migration history": the second
	// is what the query would answer if the existence check were missing.
	if !strings.Contains(err.Error(), "no migration history") {
		t.Fatalf("error should say the history is missing: %v", err)
	}
}

func TestCheckSchemaAcceptsAnEmptyHistoryWhenNothingIsExpected(t *testing.T) {
	url := dbtest.Migrated(t, dbtest.BaseURL(t))
	if err := CheckSchema(context.Background(), connect(t, url), nil); err != nil {
		t.Fatalf("CheckSchema: %v", err)
	}
}

func TestCheckSchemaRefusesAnEmptyHistoryWhenAMigrationIsExpected(t *testing.T) {
	url := dbtest.Migrated(t, dbtest.BaseURL(t))
	err := CheckSchema(context.Background(), connect(t, url), []string{"20261202000001"})
	if err == nil || !strings.Contains(err.Error(), "20261202000001") {
		t.Fatalf("error should name the missing migration: %v", err)
	}
}

func TestCheckSchemaAcceptsAppliedMigrations(t *testing.T) {
	url := dbtest.Migrated(t, dbtest.BaseURL(t), dbtest.Done("1"), dbtest.Done("2"))
	if err := CheckSchema(context.Background(), connect(t, url), []string{"1", "2"}); err != nil {
		t.Fatalf("CheckSchema: %v", err)
	}
}

func TestCheckSchemaNamesOnlyTheMissingMigrations(t *testing.T) {
	url := dbtest.Migrated(t, dbtest.BaseURL(t), dbtest.Done("1"))
	err := CheckSchema(context.Background(), connect(t, url), []string{"1", "2", "3"})
	if err == nil {
		t.Fatal("a database that lacks migrations must be refused")
	}
	if !strings.Contains(err.Error(), "2, 3") || strings.Contains(err.Error(), "1,") {
		t.Fatalf("error should name 2 and 3 only: %v", err)
	}
}

// Atlas records a migration that stopped halfway with applied < total: the
// schema is then half-migrated, which is what the check exists to refuse.
func TestCheckSchemaRefusesAMigrationThatStoppedHalfway(t *testing.T) {
	half := dbtest.Revision{Version: "1", Applied: 1, Total: 3}
	url := dbtest.Migrated(t, dbtest.BaseURL(t), half)

	err := CheckSchema(context.Background(), connect(t, url), []string{"1"})
	if err == nil {
		t.Fatal("a migration applied 1 statement out of 3 must not count as applied")
	}
}

func TestCheckSchemaAcceptsADatabaseThatIsAhead(t *testing.T) {
	url := dbtest.Migrated(t, dbtest.BaseURL(t), dbtest.Done("1"), dbtest.Done("2"))
	if err := CheckSchema(context.Background(), connect(t, url), []string{"1"}); err != nil {
		t.Fatalf("a database with more migrations than this build knows must be accepted: %v", err)
	}
}

func TestOpenMigratedChecksTheMigrationsOfThisBuild(t *testing.T) {
	base := dbtest.BaseURL(t)
	versions, err := migrations.Versions()
	if err != nil {
		t.Fatal(err)
	}
	revisions := make([]dbtest.Revision, len(versions))
	for i, v := range versions {
		revisions[i] = dbtest.Done(v)
	}

	t.Run("a migrated database is opened", func(t *testing.T) {
		db, err := OpenMigrated(context.Background(), dbtest.Migrated(t, base, revisions...))
		if err != nil {
			t.Fatalf("OpenMigrated: %v", err)
		}
		closePool(db)
	})
	t.Run("a database that was never migrated is refused", func(t *testing.T) {
		db, err := OpenMigrated(context.Background(), dbtest.NewDatabase(t, base))
		if err == nil {
			closePool(db)
			t.Fatal("OpenMigrated must refuse a database without migration history")
		}
	})
}
