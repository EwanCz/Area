package database

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/dbtest"
)

// unreachableURL points at a port nothing listens on: the connection is
// refused at once. The password is a marker the tests look for in errors.
const unreachableURL = "postgres://area:s3cret@127.0.0.1:1/area?sslmode=disable"

// quick gives up fast: 3 attempts, 10 ms apart, make 20 ms of waiting (there
// is no wait after the last attempt).
var quick = retryPolicy{attempts: 3, delay: 10 * time.Millisecond, pingTimeout: 200 * time.Millisecond}

// returnsWithin runs f and fails the test when it takes longer than limit.
func returnsWithin(t *testing.T, limit time.Duration, f func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		t.Fatalf("did not return within %s", limit)
		return nil
	}
}

func TestOpenRefusesAnEmptyURL(t *testing.T) {
	_, err := open(context.Background(), "", quick)
	if err == nil {
		t.Fatal("an empty url must be refused")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("error %q should name DATABASE_URL, the variable to set", err)
	}
}

func TestOpenRefusesAMalformedURL(t *testing.T) {
	_, err := open(context.Background(), "postgres://area:s3cret@host:notaport/area", quick)
	if err == nil {
		t.Fatal("a malformed url must be refused")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("error leaks the password: %v", err)
	}
}

func TestOpenGivesUpOnAnUnreachableDatabase(t *testing.T) {
	err := returnsWithin(t, 5*time.Second, func() error {
		_, err := open(context.Background(), unreachableURL, quick)
		return err
	})
	if err == nil {
		t.Fatal("an unreachable database must give an error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("error leaks the password: %v", err)
	}
}

// The lower bound of the attempts: one attempt must not wait afterwards, or
// start-up would hang for a delay that serves nothing.
func TestOpenDoesNotWaitAfterTheLastAttempt(t *testing.T) {
	once := retryPolicy{attempts: 1, delay: time.Hour, pingTimeout: 200 * time.Millisecond}
	err := returnsWithin(t, 5*time.Second, func() error {
		_, err := open(context.Background(), unreachableURL, once)
		return err
	})
	if err == nil {
		t.Fatal("an unreachable database must give an error")
	}
}

// A SIGTERM while waiting for the database must stop the start-up at once.
func TestOpenStopsWaitingWhenTheContextIsCanceled(t *testing.T) {
	slow := retryPolicy{attempts: 5, delay: time.Hour, pingTimeout: 200 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	err := returnsWithin(t, 5*time.Second, func() error {
		_, err := open(ctx, unreachableURL, slow)
		return err
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want one wrapping context.Canceled", err)
	}
}

// Nominal case: needs a real PostgreSQL, so it runs only when one is given,
// e.g. TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable
func TestOpenConnectsToARunningDatabase(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := open(context.Background(), url, quick)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := sqlDB.PingContext(context.Background()); err != nil {
		t.Fatalf("the returned handle does not answer: %v", err)
	}
}

func TestOpenLogsQueriesWithoutTheirValues(t *testing.T) {
	db := connect(t, dbtest.BaseURL(t))

	// GORM asks this filter for the values to print with a failed or slow query.
	filter, ok := db.Logger.(gorm.ParamsFilter)
	if !ok {
		t.Fatalf("the logger %T cannot filter the values of a query", db.Logger)
	}
	sql, vars := filter.ParamsFilter(context.Background(), "INSERT INTO users (password_hash) VALUES ($1)", "$argon2id$secret")
	if sql != "INSERT INTO users (password_hash) VALUES ($1)" || vars != nil {
		t.Errorf("ParamsFilter() = %q, %v; want the statement alone, without its values", sql, vars)
	}
}

func TestOpenLogsAFailedQueryButNotAMissingRow(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	db := connect(t, dbtest.BaseURL(t))

	var row struct{ Relname string }
	err := db.Table("pg_class").Where("relname = ?", "no_such_relation").Take(&row).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("Take() error = %v, want gorm.ErrRecordNotFound", err)
	}
	if logs.Len() != 0 {
		t.Errorf("a read that found no row logged %q", logs.String())
	}

	if err := db.Exec("SELECT * FROM no_such_table").Error; err == nil {
		t.Fatal("a query on a missing table succeeded")
	}
	if !strings.Contains(logs.String(), "no_such_table") {
		t.Errorf("a failed query logged %q, want its statement", logs.String())
	}
}
