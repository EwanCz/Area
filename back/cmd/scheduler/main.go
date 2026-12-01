// Command scheduler will put due jobs in the queue: polls, timers and webhook
// renewals. For now it only starts and waits to be stopped.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("scheduler started")
	<-ctx.Done()
	slog.Info("scheduler stopped")
}
