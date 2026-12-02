package main

import (
	"os"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/maintest"
)

func TestMain(m *testing.M) { maintest.Run(m, main) }

func TestAPIRefusesToStartWithoutDatabaseURL(t *testing.T) {
	// A free port, so that a failure of this test cannot depend on :8080.
	res := maintest.Exit(t, "API_ADDR=127.0.0.1:0")

	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "DATABASE_URL") {
		t.Fatalf("output should name DATABASE_URL, the variable to set:\n%s", res.Output)
	}
	if strings.Contains(res.Output, "api listening") {
		t.Fatalf("the API listened without a database:\n%s", res.Output)
	}
}

// Needs a real PostgreSQL, e.g. TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func TestAPIStartsWithADatabaseAndStopsOnSIGTERM(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	res := maintest.StartThenStop(t, "api listening", "DATABASE_URL="+url, "API_ADDR=127.0.0.1:0")

	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "api stopped") {
		t.Fatalf("output should end with the stop line:\n%s", res.Output)
	}
}
