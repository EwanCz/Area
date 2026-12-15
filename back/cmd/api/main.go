// Command api serves the HTTP API described in back/openapi.yaml.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	api "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/users"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// shutdownTimeout bounds how long requests in flight may run once the process
// is asked to stop.
const shutdownTimeout = 10 * time.Second

// readHeaderTimeout bounds how long a client may take to send its request
// headers, so a slow client cannot hold a connection open.
const readHeaderTimeout = 5 * time.Second

// readTimeout bounds how long a client may take to send a whole request, so a
// body sent byte by byte cannot hold a connection open. A variable so that a
// test does not wait for it.
var readTimeout = 30 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	requireConfirmation, err := boolEnv("REQUIRE_ACCOUNT_CONFIRMATION")
	if err != nil {
		slog.Error("REQUIRE_ACCOUNT_CONFIRMATION", "err", err)
		os.Exit(1)
	}

	// The port is opened only once the database answers and is migrated.
	db, err := database.OpenMigrated(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	store, err := events.NewStore(db)
	if err != nil {
		slog.Error("event store", "err", err)
		os.Exit(1)
	}
	runStore, err := runs.NewStore(db)
	if err != nil {
		slog.Error("run store", "err", err)
		os.Exit(1)
	}

	client, err := httpclient.FromEnv(os.Getenv)
	if err != nil {
		slog.Error("limits of the calls to third parties", "err", err)
		os.Exit(1)
	}

	// A broken node type stops the start-up rather than a user's run.
	nodes, err := connectors.Registry()
	if err != nil {
		slog.Error("node registry", "err", err)
		os.Exit(1)
	}

	cipher, err := connections.NewCipher(os.Getenv("TOKEN_ENCRYPTION_KEY"))
	if err != nil {
		slog.Error("key of the tokens", "err", err)
		os.Exit(1)
	}

	oauth2Configs, returnURL := connectors.OAuth2Configs(os.Getenv), os.Getenv("CONNECTIONS_RETURN_URL")
	if err := connections.CheckAddresses(oauth2Configs, returnURL); err != nil {
		slog.Error("connecting services", "err", err)
		os.Exit(1)
	}

	receivers := connectors.Receivers(os.Getenv)
	if len(receivers) == 0 {
		slog.Warn("no webhook secret is set: every webhook is answered 404")
	}

	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		slog.Error("listen", "addr", addr, "err", err)
		os.Exit(1)
	}
	slog.Info("api listening", "addr", ln.Addr().String())
	accounts := users.NewStore(db)
	accounts.RequireConfirmation = requireConfirmation
	slog.Info("account confirmation", "required", accounts.RequireConfirmation)
	if err := serve(ctx, ln, api.NewHandler(&api.Server{
		Receivers: receivers, Events: store, Users: accounts,
		Workflows: workflows.NewStore(db), Runs: runStore, Nodes: nodes,
		Connections: connections.NewStore(db, cipher), Revokers: connectors.Revokers(os.Getenv, client),
		OAuth2: oauth2Configs, ReturnURL: returnURL, HTTP: client, GitHubRepositories: connectors.GitHubRepositories(),
	})); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
	slog.Info("api stopped")
}

// boolEnv reads the variable name as a boolean: unset or empty is false, and
// a value strconv.ParseBool does not know is an error rather than false.
func boolEnv(name string) (bool, error) {
	value := os.Getenv(name)
	if value == "" {
		return false, nil
	}
	return strconv.ParseBool(value)
}

// serve answers requests on ln until ctx is done, then lets the requests in
// flight finish within shutdownTimeout.
func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: readHeaderTimeout, ReadTimeout: readTimeout}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
