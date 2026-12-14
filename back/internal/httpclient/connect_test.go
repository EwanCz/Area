package httpclient

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

// A connection that never opens cannot be made in a test on any network, so
// the dial is replaced by one that waits as long as it is allowed to.
func TestAConnectionThatNeverOpensIsGivenUpAfterTheConnectLimit(t *testing.T) {
	t.Parallel()
	hang := func(ctx context.Context, _, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	client := build(Limits{Connect: 100 * time.Millisecond, Request: 5 * time.Second}, hang)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://partner.invalid/", nil)

	start := time.Now()
	_, err := client.Do(req)

	var limit *LimitError
	if !errors.As(httpclientExplain(t, client, err), &limit) {
		t.Fatalf("error = %v, want a *LimitError", err)
	}
	if limit.Limit != 100*time.Millisecond || limit.Variable != "HTTP_CONNECT_TIMEOUT" {
		t.Errorf("limit = %s of %s, want 100ms of HTTP_CONNECT_TIMEOUT", limit.Limit, limit.Variable)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("gave up after %s, want about 100 ms: the request limit is 5 s", took)
	}
}

func TestADialRefusedAtOnceIsNotALimit(t *testing.T) {
	t.Parallel()
	refuse := func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("connection refused") }
	client := build(Limits{Connect: time.Second, Request: 5 * time.Second}, refuse)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://partner.invalid/", nil)

	_, err := client.Do(req)

	var limit *LimitError
	if err == nil || errors.As(httpclientExplain(t, client, err), &limit) {
		t.Errorf("error = %v, want the refusal as it is", err)
	}
}

func httpclientExplain(t *testing.T, client *http.Client, err error) error {
	t.Helper()
	return Explain(t.Context(), client, err)
}
