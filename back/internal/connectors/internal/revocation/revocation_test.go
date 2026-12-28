package revocation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/connections"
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

// formProvider records the one request it receives and answers status.
type formProvider struct {
	*httptest.Server
	method, contentType, query, token string
	form                              url.Values
	id, secret                        string
	hasAuth                           bool
}

func newFormProvider(t *testing.T, status int) *formProvider {
	t.Helper()
	p := &formProvider{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		p.method, p.contentType, p.query, p.form = r.Method, r.Header.Get("Content-Type"), r.URL.RawQuery, r.PostForm
		p.token = r.PostFormValue("token")
		p.id, p.secret, p.hasAuth = r.BasicAuth()
		w.WriteHeader(status)
	}))
	t.Cleanup(p.Close)
	return p
}

func TestFormTokenSendsTheTokenThatOutlivesTheOther(t *testing.T) {
	refresh := "refresh-x"
	tests := []struct {
		name       string
		connection connections.Connection
		want       string
	}{
		{"with a refresh token", connections.Connection{AccessToken: "access-x", RefreshToken: &refresh}, "refresh-x"},
		{"without a refresh token", connections.Connection{AccessToken: "access-x"}, "access-x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newFormProvider(t, http.StatusOK)
			if err := FormToken(t.Context(), httpclient.New(httpclient.Defaults), p.URL, tt.connection, nil, http.StatusOK); err != nil {
				t.Fatal(err)
			}
			if p.method != http.MethodPost || p.contentType != "application/x-www-form-urlencoded" {
				t.Errorf("sent %s as %q, want a POST of a form", p.method, p.contentType)
			}
			if p.token != tt.want || len(p.form) != 1 {
				t.Errorf("sent the form %v, want only the token %q", p.form, tt.want)
			}
			if p.query != "" {
				t.Errorf("the query is %q, want none: a url ends up in logs", p.query)
			}
		})
	}
}

func TestFormTokenAuthenticatesTheAppOnlyWhenGivenOne(t *testing.T) {
	c := connections.Connection{AccessToken: "access-x"}
	p := newFormProvider(t, http.StatusOK)
	if err := FormToken(t.Context(), httpclient.New(httpclient.Defaults), p.URL, c, &BasicAuth{ID: "app-id", Secret: "app-secret"}, http.StatusOK); err != nil {
		t.Fatal(err)
	}
	if !p.hasAuth || p.id != "app-id" || p.secret != "app-secret" {
		t.Errorf("sent the basic auth %q %q (set: %v), want the app's", p.id, p.secret, p.hasAuth)
	}
	p = newFormProvider(t, http.StatusOK)
	if err := FormToken(t.Context(), httpclient.New(httpclient.Defaults), p.URL, c, nil, http.StatusOK); err != nil {
		t.Fatal(err)
	}
	if p.hasAuth {
		t.Errorf("sent a basic auth, want none")
	}
}

func TestFormTokenFailsUnlessTheProviderAnswersTheStatusWanted(t *testing.T) {
	c := connections.Connection{AccessToken: "access-x"}
	tests := []struct {
		answer, want int
		wantErr      bool
	}{
		{http.StatusOK, http.StatusOK, false},
		{http.StatusNoContent, http.StatusNoContent, false},
		{http.StatusNoContent, http.StatusOK, true}, // another success is not the one wanted
		{http.StatusBadRequest, http.StatusOK, true},
		{http.StatusServiceUnavailable, http.StatusOK, true},
	}
	for _, tt := range tests {
		p := newFormProvider(t, tt.answer)
		err := FormToken(t.Context(), httpclient.New(httpclient.Defaults), p.URL, c, nil, tt.want)
		if (err != nil) != tt.wantErr {
			t.Errorf("the provider answering %d, wanting %d: err = %v, want an error: %v", tt.answer, tt.want, err, tt.wantErr)
		}
		if err != nil && strings.Contains(err.Error(), "access-x") {
			t.Errorf("the error %q holds the token", err)
		}
	}
}

func TestFormTokenDoesNotFollowARedirect(t *testing.T) {
	followed := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer elsewhere.Close()
	provider := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer provider.Close()
	err := FormToken(t.Context(), httpclient.NoRedirect(httpclient.New(httpclient.Defaults)), provider.URL, connections.Connection{AccessToken: "access-x"}, nil, http.StatusOK)
	if err == nil || followed {
		t.Errorf("FormToken() = %v, followed %v; want an error and no second request", err, followed)
	}
}

// Go's errors hold the address of the request: the token is in the body, but
// an endpoint that held a credential must not reach the logs either.
func TestFormTokenKeepsTheTokenAndTheAddressOutOfItsErrors(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close() // connections to its address are refused
	c := connections.Connection{AccessToken: "access-x"}
	for name, endpoint := range map[string]string{
		"unreachable":  closed.URL + "/revoke/endpoint-secret",
		"unbuildable":  "http://[::1/endpoint-secret", // not a URL: NewRequest fails
		"unsupported":  "ftp://provider.example/endpoint-secret",
		"no host":      "/endpoint-secret",
		"control char": "http://provider.example/\x7f-endpoint-secret",
	} {
		err := FormToken(t.Context(), httpclient.New(httpclient.Defaults), endpoint, c, &BasicAuth{ID: "app-id", Secret: "app-secret"}, http.StatusOK)
		if err == nil {
			t.Errorf("%s: FormToken() succeeded, want an error", name)
			continue
		}
		for _, leak := range []string{"access-x", "app-secret", "endpoint-secret"} {
			if strings.Contains(err.Error(), leak) {
				t.Errorf("%s: the error %q holds %q", name, err, leak)
			}
		}
	}
}
