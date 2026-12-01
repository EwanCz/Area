// Command worker will take jobs from the queue and run the workflows. For now
// it only starts and waits to be stopped.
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

	slog.Info("worker started")
	<-ctx.Done()
	slog.Info("worker stopped")
}
