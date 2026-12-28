package node_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
)

func TestCodeOf(t *testing.T) {
	cause := errors.New("discord answered 429")
	failure := node.Fail("discord.rate_limited", cause)
	tests := map[string]struct {
		err  error
		want string
	}{
		"no error":              {nil, ""},
		"an error without code": {io.EOF, ""},
		"a failure":             {failure, "discord.rate_limited"},
		"a wrapped failure":     {fmt.Errorf("step %q: %w", "node_1", failure), "discord.rate_limited"},
		"the first of two":      {node.Fail("a.first", node.Fail("a.second", io.EOF)), "a.first"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := node.CodeOf(tt.err); got != tt.want {
				t.Errorf("CodeOf(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
	if !errors.Is(failure, cause) {
		t.Error("a Failure does not wrap its cause")
	}
	if got := failure.Error(); got != cause.Error() {
		t.Errorf("Error() = %q, want the text of the cause %q", got, cause.Error())
	}
}
