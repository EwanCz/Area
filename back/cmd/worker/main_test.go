package main

import (
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/maintest"
	"github.com/EwanCz/Area/back/migrations"
)

func TestMain(m *testing.M) { maintest.Run(m, main) }

func TestWorkerRefusesToStartWithoutDatabaseURL(t *testing.T) {
	res := maintest.Exit(t)

	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "DATABASE_URL") {
		t.Fatalf("output should name DATABASE_URL, the variable to set:\n%s", res.Output)
	}
	if strings.Contains(res.Output, "worker started") {
		t.Fatalf("the worker started without a database:\n%s", res.Output)
	}
}

// The database tests below need a real PostgreSQL, e.g.
// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable

func TestWorkerRefusesADatabaseThatWasNeverMigrated(t *testing.T) {
	url := dbtest.NewDatabase(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, "DATABASE_URL="+url)

	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "no migration history") {
		t.Fatalf("output should say the migrations were not applied:\n%s", res.Output)
	}
	if strings.Contains(res.Output, "worker started") {
		t.Fatalf("the worker started on a database that was never migrated:\n%s", res.Output)
	}
}

func TestWorkerStartsOnAMigratedDatabaseAndStopsOnSIGTERM(t *testing.T) {
	versions, err := migrations.Versions()
	if err != nil {
		t.Fatal(err)
	}
	revisions := make([]dbtest.Revision, len(versions))
	for i, v := range versions {
		revisions[i] = dbtest.Done(v)
	}
	url := dbtest.Migrated(t, dbtest.BaseURL(t), revisions...)

	res := maintest.StartThenStop(t, "worker started", "DATABASE_URL="+url)

	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "worker stopped") {
		t.Fatalf("output should end with the stop line:\n%s", res.Output)
	}
}
