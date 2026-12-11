package main

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/dbtest"
)

// A nil Ready or Tokens would let a run start, or fail, whatever is connected.
func TestTheEngineOfTheWorkerReadsTheConnections(t *testing.T) {
	db := dbtest.MigratedDB(t)
	registry, err := connectors.Registry()
	if err != nil {
		t.Fatal(err)
	}
	e := newEngine(db, registry, func(string) string { return "" })
	if err := e.Ready(t.Context(), uuid.New(), []string{"github"}); !errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Ready() of a user without a connection = %v, want ErrBlocked", err)
	}
	if _, err := e.Tokens(t.Context(), uuid.New(), "github"); !errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Tokens() of a user without a connection = %v, want ErrBlocked", err)
	}
}
