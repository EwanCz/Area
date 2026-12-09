// Package database opens the PostgreSQL connection shared by the API and the worker.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	// defaultAttempts and defaultDelay give a database that starts together
	// with the server (Docker Compose) up to 9 pauses of 2 s, 18 s, to be ready.
	defaultAttempts    = 10
	defaultDelay       = 2 * time.Second
	defaultPingTimeout = 2 * time.Second

	// The pool is shared by the requests or the jobs of one process; the
	// maximum stays well under PostgreSQL's default of 100 connections so
	// that several replicas fit.
	maxOpenConns    = 10
	maxIdleConns    = 5
	connMaxLifetime = 30 * time.Minute
)

// queryLog makes GORM log failed and slow queries without the values bound to
// them: they hold password hashes, emails and workflow parameters that have no
// place in the logs. The threshold and the level are GORM's defaults.
var queryLog = logger.Config{
	SlowThreshold:        200 * time.Millisecond,
	LogLevel:             logger.Warn,
	ParameterizedQueries: true,
}

// retryPolicy says how long to wait for a database that is not ready yet.
type retryPolicy struct {
	attempts    int
	delay       time.Duration
	pingTimeout time.Duration
}

// Open connects to the database at url, waiting for it if it is not ready yet.
// The url is never put in an error or a log: it holds the password.
func Open(ctx context.Context, url string) (*gorm.DB, error) {
	return open(ctx, url, retryPolicy{
		attempts:    defaultAttempts,
		delay:       defaultDelay,
		pingTimeout: defaultPingTimeout,
	})
}

func open(ctx context.Context, url string, p retryPolicy) (*gorm.DB, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL is empty: set it to the PostgreSQL connection url")
	}
	// GORM pings on open, without a timeout; the ping is done by waitUntilReachable.
	// Queries are logged through slog, like the rest of the back end; the
	// default logger is read here, after main may have replaced it.
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.NewSlogLogger(slog.Default(), queryLog),
	})
	if err != nil {
		return nil, fmt.Errorf("opening the database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("getting the connection pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(maxOpenConns)
	sqlDB.SetMaxIdleConns(maxIdleConns)
	sqlDB.SetConnMaxLifetime(connMaxLifetime)

	if err := waitUntilReachable(ctx, sqlDB, p); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}

// waitUntilReachable pings the database up to p.attempts times, p.delay apart,
// and stops at once when ctx is done. There is no wait after the last attempt.
func waitUntilReachable(ctx context.Context, sqlDB *sql.DB, p retryPolicy) error {
	attempts := max(p.attempts, 1)
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err = ping(ctx, sqlDB, p.pingTimeout); err == nil {
			return nil
		}
		if attempt == attempts {
			break
		}
		slog.Warn("database not reachable yet", "attempt", attempt, "of", attempts, "err", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for the database: %w", ctx.Err())
		case <-time.After(p.delay):
		}
	}
	return fmt.Errorf("database unreachable after %d attempts: %w", attempts, err)
}

// ping asks the database to answer within timeout.
func ping(ctx context.Context, sqlDB *sql.DB, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return sqlDB.PingContext(ctx)
}
