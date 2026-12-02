package main

import (
	"os"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/maintest"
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

// Needs a real PostgreSQL, e.g. TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func TestWorkerStartsWithADatabaseAndStopsOnSIGTERM(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	res := maintest.StartThenStop(t, "worker started", "DATABASE_URL="+url)

	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "worker stopped") {
		t.Fatalf("output should end with the stop line:\n%s", res.Output)
	}
}
