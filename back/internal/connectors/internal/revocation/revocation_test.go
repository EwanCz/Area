package revocation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/httpclient"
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
	if err := Send(httpclient.New(httpclient.Defaults), request(t, ctx, slow.URL), http.StatusOK); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Send() = %v, want a deadline exceeded", err)
	}
}

func TestSendGivesUpAtTheRequestLimitOfTheSharedClient(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer slow.Close()
	defer close(release)
	client := httpclient.New(httpclient.Limits{Connect: time.Second, Request: 100 * time.Millisecond})
	start := time.Now()
	err := Send(client, request(t, t.Context(), slow.URL), http.StatusOK)
	var limit *httpclient.LimitError
	if !errors.As(err, &limit) || !strings.Contains(err.Error(), "HTTP_REQUEST_TIMEOUT") {
		t.Errorf("Send() = %v, want the request limit of the client", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("gave up after %s, want about 100 ms", took)
	}
}

func TestSendDoesNotFollowARedirect(t *testing.T) {
	followed := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer elsewhere.Close()
	provider := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer provider.Close()
	if err := Send(httpclient.NoRedirect(httpclient.New(httpclient.Defaults)), request(t, t.Context(), provider.URL), http.StatusOK); err == nil || followed {
		t.Errorf("Send() = %v, followed %v; want an error and no second request", err, followed)
	}
}

func TestSendAcceptsAnyOfTheStatusesWanted(t *testing.T) {
	for status, wantErr := range map[int]bool{http.StatusNoContent: false, http.StatusNotFound: false, http.StatusOK: true, http.StatusInternalServerError: true} {
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		err := Send(httpclient.New(httpclient.Defaults), request(t, t.Context(), provider.URL), http.StatusNoContent, http.StatusNotFound)
		provider.Close()
		if (err != nil) != wantErr {
			t.Errorf("the provider answering %d: Send() = %v, want an error: %v", status, err, wantErr)
		}
	}
}

// A credential in the path of the address, such as a webhook token, must not
// reach the logs through the error of a call that failed.
func TestSendKeepsTheAddressOutOfItsErrors(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close() // connections to its address are refused
	err := Send(httpclient.New(httpclient.Defaults), request(t, t.Context(), closed.URL+"/webhooks/1/secret-token"), http.StatusOK)
	if err == nil || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), closed.URL) {
		t.Errorf("Send() = %v, want an error without the address", err)
	}
}
