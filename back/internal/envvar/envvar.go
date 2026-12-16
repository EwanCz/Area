// Package envvar reads typed values from the environment, so that every
// variable of the same type is read, and refused, the same way.
package envvar

import (
	"fmt"
	"strconv"
	"time"
)

// Bool reads the variable name with getenv (os.Getenv outside tests) as a
// boolean, as strconv.ParseBool reads it ("true", "false", "1", "0"…). An
// unset or empty variable gives def; any other value is an error naming the
// variable, never def.
func Bool(getenv func(string) string, name string, def bool) (bool, error) {
	text := getenv(name)
	if text == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(text)
	if err != nil {
		return false, fmt.Errorf("%s: %q is not true or false", name, text)
	}
	return b, nil
}

// Duration reads the variable name with getenv (os.Getenv outside tests) as a
// Go duration ("5s", "90s", "5m"). An unset or empty variable gives def. A
// value that is not a duration, or not a positive one, is an error naming the
// variable.
func Duration(getenv func(string) string, name string, def time.Duration) (time.Duration, error) {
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
