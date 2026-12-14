package main

import (
	"strings"
	"testing"
	"time"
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
