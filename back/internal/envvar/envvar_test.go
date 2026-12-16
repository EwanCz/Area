package envvar_test

import (
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/envvar"
)

func TestBoolReadsTrueOrFalseAndRefusesAnythingElse(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, value string
		def, want   bool
		wantErr     string
	}{
		{"unset gives the default true", "", true, true, ""},
		{"unset gives the default false", "", false, false, ""},
		{"false against a default true", "false", true, false, ""},
		{"true against a default false", "true", false, true, ""},
		{"a word that is neither", "yes", true, false, `FLAG: "yes" is not true or false`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := envvar.Bool(func(string) string { return tt.value }, "FLAG", tt.def)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("Bool(%q) error = %v, want %q", tt.value, err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Bool(%q) = %v, %v; want %v", tt.value, got, err, tt.want)
			}
		})
	}
}

func TestDurationReadsAPositiveGoDuration(t *testing.T) {
	t.Parallel()
	const def = 7 * time.Second
	for _, tt := range []struct {
		name, value string
		want        time.Duration
		wantErr     string
	}{
		{"unset", "", def, ""},
		{"seconds", "90s", 90 * time.Second, ""},
		{"one nanosecond, the smallest positive", "1ns", time.Nanosecond, ""},
		{"zero", "0s", 0, "LIMIT: 0s is not a positive duration"},
		{"negative", "-1s", 0, "LIMIT: -1s is not a positive duration"},
		{"no unit", "15", 0, `LIMIT: time: missing unit in duration "15"`},
		{"not a duration", "soon", 0, `LIMIT: time: invalid duration "soon"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := envvar.Duration(func(string) string { return tt.value }, "LIMIT", def)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("Duration(%q) error = %v, want %q", tt.value, err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Duration(%q) = %v, %v; want %v", tt.value, got, err, tt.want)
			}
		})
	}
}
