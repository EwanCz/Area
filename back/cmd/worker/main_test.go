package main

import (
	"os"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/maintest"
)

// The child process runs main, or the worker of the kill test when that test
// names its folder of calls.
func TestMain(m *testing.M) {
	maintest.Run(m, func() {
		if dir := os.Getenv(envCallsDir); dir != "" {
			killableWorker(dir)
			return
		}
		main()
	})
}

func TestWorkerRefusesToStartWithARescueNotLongerThanTheJobTimeout(t *testing.T) {
	// The default timeout is 5m: an equal rescue would take a job back from a
	// worker that may still be running it.
	res := maintest.Exit(t, "WORKER_RESCUE_AFTER=5m")
	if res.ExitCode != 1 || !strings.Contains(res.Output, "WORKER_RESCUE_AFTER (5m0s) must be longer than WORKER_JOB_TIMEOUT (5m0s)") ||
		strings.Contains(res.Output, "worker started") {
		t.Fatalf("exit code %d, want 1 naming WORKER_RESCUE_AFTER; output:\n%s", res.ExitCode, res.Output)
	}
}

func TestWorkerRefusesToStartWithAConcurrencyThatIsNotAPositiveInteger(t *testing.T) {
	for _, value := range []string{"0", "-1", "abc", "33"} {
		res := maintest.Exit(t, "WORKER_CONCURRENCY="+value)
		if res.ExitCode != 1 || !strings.Contains(res.Output, "WORKER_CONCURRENCY") || strings.Contains(res.Output, "worker started") {
			t.Errorf("WORKER_CONCURRENCY=%s: exit code %d, want 1 naming WORKER_CONCURRENCY; output:\n%s", value, res.ExitCode, res.Output)
		}
	}
}

func TestWorkerRefusesToStartWithARetentionShorterThanThreeDays(t *testing.T) {
	for _, value := range []string{"71h", "abc", "30d"} {
		res := maintest.Exit(t, "EVENT_RETENTION="+value)
		if res.ExitCode != 1 || !strings.Contains(res.Output, "EVENT_RETENTION") || strings.Contains(res.Output, "worker started") {
			t.Errorf("EVENT_RETENTION=%s: exit code %d, want 1 naming EVENT_RETENTION; output:\n%s", value, res.ExitCode, res.Output)
		}
	}
}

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
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))

	res := maintest.StartThenStop(t, "worker started", "DATABASE_URL="+url, "TOKEN_ENCRYPTION_KEY="+dbtest.TokenKey, "WORKER_CONCURRENCY=2")

	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "concurrency=2") {
		t.Fatalf("the start line should say how many jobs the worker runs at once:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "worker stopped") {
		t.Fatalf("output should end with the stop line:\n%s", res.Output)
	}
}
