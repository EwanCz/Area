// Command worker will take jobs from the queue and run the workflows. For now
// it connects to the database, then waits to be stopped.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/EwanCz/Area/back/internal/database"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if _, err := database.OpenMigrated(ctx, os.Getenv("DATABASE_URL")); err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}

	slog.Info("worker started")
	<-ctx.Done()
	slog.Info("worker stopped")
}
