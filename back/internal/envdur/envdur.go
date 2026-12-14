// Package envdur reads a duration set in an environment variable.
package envdur

import (
	"fmt"
	"time"
)

// Read returns the Go duration ("90s", "5m") that getenv gives for name, or def
// when the variable is unset or empty. It refuses text that is not a duration
// and a duration that is not positive, with an error that starts with name.
func Read(getenv func(string) string, name string, def time.Duration) (time.Duration, error) {
	text := getenv(name)
	if text == "" {
		return def, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s: %s is not a positive duration", name, text)
	}
	return d, nil
}
