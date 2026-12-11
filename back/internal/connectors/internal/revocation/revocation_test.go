package revocation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func request(t *testing.T, ctx context.Context, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("token=x"))
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestSendGivesUpAtTheDeadlineOfItsContext(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer slow.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := Send(request(t, ctx, slow.URL), http.StatusOK); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Send() = %v, want a deadline exceeded", err)
	}
}

func TestSendDoesNotFollowARedirect(t *testing.T) {
	followed := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer elsewhere.Close()
	provider := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer provider.Close()
	if err := Send(request(t, t.Context(), provider.URL), http.StatusOK); err == nil || followed {
		t.Errorf("Send() = %v, followed %v; want an error and no second request", err, followed)
	}
}
