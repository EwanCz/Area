package main

import (
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/maintest"
)

func TestMain(m *testing.M) { maintest.Run(m, main) }

// A free port, so that a failure of these tests cannot depend on :8080.
const freePort = "API_ADDR=127.0.0.1:0"

func TestAPIRefusesToStartWithoutDatabaseURL(t *testing.T) {
	res := maintest.Exit(t, freePort)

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

func TestAPIRefusesAnUnknownValueOfRequireAccountConfirmation(t *testing.T) {
	res := maintest.Exit(t, freePort, "REQUIRE_ACCOUNT_CONFIRMATION=yes")

	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "REQUIRE_ACCOUNT_CONFIRMATION") {
		t.Fatalf("output should name REQUIRE_ACCOUNT_CONFIRMATION:\n%s", res.Output)
	}
}

// The database tests below need a real PostgreSQL, e.g.
// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable

func TestAPIRefusesADatabaseThatWasNeverMigrated(t *testing.T) {
	url := dbtest.NewDatabase(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, freePort, "DATABASE_URL="+url)

	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "no migration history") {
		t.Fatalf("output should say the migrations were not applied:\n%s", res.Output)
	}
	if strings.Contains(res.Output, "api listening") {
		t.Fatalf("the API listened on a database that was never migrated:\n%s", res.Output)
	}
}

func TestAPIStartsOnAMigratedDatabaseAndStopsOnSIGTERM(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))

	res := maintest.StartThenStop(t, "api listening", freePort, "DATABASE_URL="+url, "TOKEN_ENCRYPTION_KEY="+dbtest.TokenKey)

	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "api stopped") {
		t.Fatalf("output should end with the stop line:\n%s", res.Output)
	}
}

func TestAPIRefusesToStartWithoutWhereToSendAConnectedUser(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	env := []string{freePort, "DATABASE_URL=" + url, "TOKEN_ENCRYPTION_KEY=" + dbtest.TokenKey, "GITHUB_CLIENT_ID=id",
		"GITHUB_CLIENT_SECRET=s", "GITHUB_REDIRECT_URL=http://localhost:8080/api/connections/github/callback"}
	res := maintest.Exit(t, env...)
	if res.ExitCode != 1 || !strings.Contains(res.Output, "CONNECTIONS_RETURN_URL") || strings.Contains(res.Output, "api listening") {
		t.Errorf("exit code %d, want 1 naming CONNECTIONS_RETURN_URL; output:\n%s", res.ExitCode, res.Output)
	}
	res = maintest.StartThenStop(t, "api listening", append(env, "CONNECTIONS_RETURN_URL=http://localhost:5173/services")...)
	if res.ExitCode != 0 {
		t.Errorf("exit code = %d once it is set, want 0; output:\n%s", res.ExitCode, res.Output)
	}
}

func TestAPIRefusesToStartWithoutTheKeyOfTheTokens(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, freePort, "DATABASE_URL="+url)
	if res.ExitCode != 1 || !strings.Contains(res.Output, "TOKEN_ENCRYPTION_KEY") || strings.Contains(res.Output, "api listening") {
		t.Errorf("exit code %d, want 1 naming TOKEN_ENCRYPTION_KEY; output:\n%s", res.ExitCode, res.Output)
	}
}

func TestAPIRefusesAnInvalidLimitOfTheCallsToThirdParties(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, freePort, "DATABASE_URL="+url, "TOKEN_ENCRYPTION_KEY="+dbtest.TokenKey, "HTTP_CONNECT_TIMEOUT=-1s")
	if res.ExitCode != 1 || !strings.Contains(res.Output, "HTTP_CONNECT_TIMEOUT") || strings.Contains(res.Output, "api listening") {
		t.Errorf("exit code %d, want 1 naming HTTP_CONNECT_TIMEOUT; output:\n%s", res.ExitCode, res.Output)
	}
}

// The API says at start-up whether it lets unconfirmed accounts log in, and
// requires a confirmation unless told otherwise.
func TestAPILogsWhetherItRequiresAccountConfirmation(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	for _, tt := range []struct{ value, want string }{
		{"", "required=true"},
		{"false", "required=false"},
		{"true", "required=true"},
		{"1", "required=true"},
	} {
		res := maintest.StartThenStop(t, "api listening", freePort, "DATABASE_URL="+url,
			"TOKEN_ENCRYPTION_KEY="+dbtest.TokenKey, "REQUIRE_ACCOUNT_CONFIRMATION="+tt.value)
		if !strings.Contains(res.Output, "account confirmation") || !strings.Contains(res.Output, tt.want) {
			t.Errorf("REQUIRE_ACCOUNT_CONFIRMATION=%q: output should say %s:\n%s", tt.value, tt.want, res.Output)
		}
	}
}
