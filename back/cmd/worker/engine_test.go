package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/maintest"
)

// A nil Ready or Tokens would let a run start, or fail, whatever is connected.
func TestTheEngineOfTheWorkerReadsTheConnections(t *testing.T) {
	db := dbtest.MigratedDB(t)
	registry, err := connectors.Registry()
	if err != nil {
		t.Fatal(err)
	}
	e, err := newEngine(db, registry, func(name string) string {
		return map[string]string{"TOKEN_ENCRYPTION_KEY": dbtest.TokenKey}[name]
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Ready(t.Context(), uuid.New(), []string{"github"}); !errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Ready() of a user without a connection = %v, want ErrBlocked", err)
	}
	if _, err := e.Tokens(t.Context(), uuid.New(), "github"); !errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Tokens() of a user without a connection = %v, want ErrBlocked", err)
	}
}

func TestWorkerRefusesToStartWithoutTheKeyOfTheTokens(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, "DATABASE_URL="+url)
	if res.ExitCode != 1 || !strings.Contains(res.Output, "TOKEN_ENCRYPTION_KEY") || strings.Contains(res.Output, "worker started") {
		t.Errorf("exit code %d, want 1 naming TOKEN_ENCRYPTION_KEY; output:\n%s", res.ExitCode, res.Output)
	}
}
