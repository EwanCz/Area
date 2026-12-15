package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/maintest"
)

// A nil Ready, Tokens or Webhooks would let a run start, or fail, whatever is
// connected.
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
	if _, err := e.Webhooks(t.Context(), uuid.New(), "discord"); !errors.Is(err, connections.ErrBlocked) {
		t.Errorf("Webhooks() of a user without a connection = %v, want ErrBlocked", err)
	}
}

// The engine hands its client to every node: one without the limits would let
// a partner that never answers hold a run.
func TestTheEngineOfTheWorkerCallsThirdPartiesWithTheConfiguredLimits(t *testing.T) {
	db := dbtest.MigratedDB(t)
	registry, err := connectors.Registry()
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		env  map[string]string
		want time.Duration
	}{
		"defaults":     {nil, 15 * time.Second},
		"configured":   {map[string]string{"HTTP_REQUEST_TIMEOUT": "2s"}, 2 * time.Second},
		"milliseconds": {map[string]string{"HTTP_REQUEST_TIMEOUT": "250ms"}, 250 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			e, err := newEngine(db, registry, func(name string) string {
				if name == "TOKEN_ENCRYPTION_KEY" {
					return dbtest.TokenKey
				}
				return tt.env[name]
			})
			if err != nil {
				t.Fatal(err)
			}
			if e.HTTP == nil || e.HTTP.Timeout != tt.want {
				t.Errorf("the engine's client has the request limit %v, want %v", e.HTTP, tt.want)
			}
		})
	}
}

func TestWorkerRefusesToStartWithAnInvalidHTTPLimit(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, "DATABASE_URL="+url, "TOKEN_ENCRYPTION_KEY="+dbtest.TokenKey, "HTTP_REQUEST_TIMEOUT=soon")
	if res.ExitCode != 1 || !strings.Contains(res.Output, "HTTP_REQUEST_TIMEOUT") || strings.Contains(res.Output, "worker started") {
		t.Errorf("exit code %d, want 1 naming HTTP_REQUEST_TIMEOUT; output:\n%s", res.ExitCode, res.Output)
	}
}

func TestWorkerRefusesToStartWithoutTheKeyOfTheTokens(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, "DATABASE_URL="+url)
	if res.ExitCode != 1 || !strings.Contains(res.Output, "TOKEN_ENCRYPTION_KEY") || strings.Contains(res.Output, "worker started") {
		t.Errorf("exit code %d, want 1 naming TOKEN_ENCRYPTION_KEY; output:\n%s", res.ExitCode, res.Output)
	}
}
