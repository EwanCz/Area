package envdur_test

import (
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/envdur"
)

func TestRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, value string
		want        time.Duration
		wantErr     string
	}{
		{"unset takes the default", "", 7 * time.Second, ""},
		{"a duration", "2m", 2 * time.Minute, ""},
		{"one nanosecond is the smallest positive", "1ns", time.Nanosecond, ""},
		{"zero is refused", "0s", 0, "WAIT: 0s is not a positive duration"},
		{"a negative duration is refused", "-5s", 0, "WAIT: -5s is not a positive duration"},
		{"a number without unit is refused", "60", 0, "WAIT: "},
		{"text is refused", "often", 0, "WAIT: "},
	} {
		got, err := envdur.Read(func(name string) string {
			if name != "WAIT" {
				t.Errorf("read %s, want WAIT", name)
			}
			return c.value
		}, "WAIT", 7*time.Second)
		if got != c.want || (err == nil) != (c.wantErr == "") || (err != nil && !strings.HasPrefix(err.Error(), c.wantErr)) {
			t.Errorf("%s: Read(%q) = %v, %v; want %v, error starting %q", c.name, c.value, got, err, c.want, c.wantErr)
		}
	}
}
