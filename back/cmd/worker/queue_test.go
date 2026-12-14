package main

import (
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
)

func TestReadTimeoutsTakesTheDefaultsAndRefusesARescueNotLongerThanTheTimeout(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    timeouts
		refused string // the variable the error names; empty when accepted
	}{
		{name: "unset", want: timeouts{job: 5 * time.Minute, rescueAfter: 6 * time.Minute}},
		{name: "both set", env: map[string]string{"WORKER_JOB_TIMEOUT": "90s", "WORKER_RESCUE_AFTER": "2m"},
			want: timeouts{job: 90 * time.Second, rescueAfter: 2 * time.Minute}},
		{name: "rescue one nanosecond longer", env: map[string]string{"WORKER_JOB_TIMEOUT": "1m", "WORKER_RESCUE_AFTER": "1m0.000000001s"},
			want: timeouts{job: time.Minute, rescueAfter: time.Minute + time.Nanosecond}},
		{name: "rescue equal to the timeout", env: map[string]string{"WORKER_JOB_TIMEOUT": "1m", "WORKER_RESCUE_AFTER": "1m"}, refused: "WORKER_RESCUE_AFTER"},
		{name: "rescue shorter", env: map[string]string{"WORKER_RESCUE_AFTER": "4m"}, refused: "WORKER_RESCUE_AFTER"},
		{name: "timeout past the default rescue", env: map[string]string{"WORKER_JOB_TIMEOUT": "6m"}, refused: "WORKER_RESCUE_AFTER"},
		{name: "not a duration", env: map[string]string{"WORKER_JOB_TIMEOUT": "five minutes"}, refused: "WORKER_JOB_TIMEOUT"},
		{name: "a number without unit", env: map[string]string{"WORKER_RESCUE_AFTER": "360"}, refused: "WORKER_RESCUE_AFTER"},
		{name: "zero", env: map[string]string{"WORKER_JOB_TIMEOUT": "0s"}, refused: "WORKER_JOB_TIMEOUT"},
		{name: "negative", env: map[string]string{"WORKER_JOB_TIMEOUT": "-1m"}, refused: "WORKER_JOB_TIMEOUT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readTimeouts(func(name string) string { return tt.env[name] })
			if tt.refused != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tt.refused) {
					t.Fatalf("readTimeouts = %+v, %v; want an error naming %s first", got, err, tt.refused)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("readTimeouts = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestReadConcurrencyTakesTheDefaultAndRefusesWhatIsNotAnIntegerFromOneToTheBound(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    int
		refused bool
	}{
		{name: "unset", value: "", want: 4},
		{name: "the smallest", value: "1", want: 1},
		{name: "two", value: "2", want: 2},
		{name: "the bound", value: "32", want: 32},
		{name: "one past the bound", value: "33", refused: true},
		{name: "zero", value: "0", refused: true},
		{name: "negative", value: "-1", refused: true},
		{name: "text", value: "abc", refused: true},
		{name: "a decimal", value: "4.5", refused: true},
		{name: "an exponent", value: "1e1", refused: true},
		{name: "spaces around", value: " 4 ", refused: true},
		{name: "past the range of an integer", value: "99999999999999999999", refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readConcurrency(func(name string) string {
				if name == "WORKER_CONCURRENCY" {
					return tt.value
				}
				return ""
			})
			if tt.refused {
				if err == nil || !strings.HasPrefix(err.Error(), "WORKER_CONCURRENCY") {
					t.Fatalf("readConcurrency(%q) = %d, %v; want an error naming WORKER_CONCURRENCY", tt.value, got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("readConcurrency(%q) = %d, %v; want %d", tt.value, got, err, tt.want)
			}
		})
	}
}

func TestTheDatabasePoolOfTheWorkerHoldsOneConnectionPerRunningJob(t *testing.T) {
	f := newFixture(t) // opened by database.Open: 10 connections
	for _, tt := range []struct{ concurrency, want int }{{1, 10}, {4, 10}, {10, 10}, {11, 11}, {maxConcurrency, maxConcurrency}} {
		if err := sizeDatabasePool(f.db, tt.concurrency); err != nil {
			t.Fatal(err)
		}
		sqlDB, err := f.db.DB()
		if err != nil {
			t.Fatal(err)
		}
		if got := sqlDB.Stats().MaxOpenConnections; got != tt.want {
			t.Errorf("concurrency %d: %d connections, want %d", tt.concurrency, got, tt.want)
		}
	}
}

func TestTheQueuePoolDoesNotGrowWithTheConcurrency(t *testing.T) {
	f := newFixture(t)
	_, pool, err := newQueue(t.Context(), f.url, river.NewWorkers(), defaultTimeouts, maxConcurrency)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if got := pool.Config().MaxConns; got != queueConns {
		t.Fatalf("queue pool of %d connections at concurrency %d, want %d", got, maxConcurrency, queueConns)
	}
}
