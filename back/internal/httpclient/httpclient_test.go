package httpclient_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/httpclient"
)

// quick is a limit no test waits for; the timeouts under test are shorter.
const quick = 2 * time.Second

func TestReadLimitsTakesTheDefaultsAndRefusesAnInvalidValue(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		env     map[string]string
		want    httpclient.Limits
		wantErr string
	}{
		{"nothing set", nil, httpclient.Limits{Connect: 5 * time.Second, Request: 15 * time.Second}, ""},
		{"both set", map[string]string{"HTTP_CONNECT_TIMEOUT": "2s", "HTTP_REQUEST_TIMEOUT": "1m"}, httpclient.Limits{Connect: 2 * time.Second, Request: time.Minute}, ""},
		{"only the request set", map[string]string{"HTTP_REQUEST_TIMEOUT": "500ms"}, httpclient.Limits{Connect: 5 * time.Second, Request: 500 * time.Millisecond}, ""},
		{"zero connect", map[string]string{"HTTP_CONNECT_TIMEOUT": "0s"}, httpclient.Limits{}, "HTTP_CONNECT_TIMEOUT: 0s is not a positive duration"},
		{"no unit", map[string]string{"HTTP_REQUEST_TIMEOUT": "15"}, httpclient.Limits{}, `HTTP_REQUEST_TIMEOUT: time: missing unit in duration "15"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := httpclient.ReadLimits(func(name string) string { return tt.env[name] })
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("ReadLimits() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("ReadLimits() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

// get sends a GET to url with client, reads the whole body, and returns the
// error, explained, with how long it took.
func get(t *testing.T, client *http.Client, url string) (took time.Duration, err error) {
	t.Helper()
	ctx := t.Context()
	start := time.Now()
	defer func() { took = time.Since(start) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, httpclient.Explain(ctx, client, err)
	}
	defer func() { _ = res.Body.Close() }()
	if _, err := io.ReadAll(res.Body); err != nil {
		return 0, httpclient.Explain(ctx, client, err)
	}
	return 0, nil
}

func wantLimit(t *testing.T, err error, variable string, limit time.Duration) {
	t.Helper()
	var got *httpclient.LimitError
	if !errors.As(err, &got) {
		t.Fatalf("error = %v, want a *LimitError", err)
	}
	if got.Limit != limit || got.Variable != variable {
		t.Errorf("limit = %s of %s, want %s of %s", got.Limit, got.Variable, limit, variable)
	}
	if text := err.Error(); !strings.Contains(text, limit.String()) || !strings.Contains(text, variable) {
		t.Errorf("error %q names neither the limit %s nor its variable %s", text, limit, variable)
	}
}

func TestAServerThatNeverAnswersIsGivenUpAfterTheRequestLimit(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(srv.Close)
	client := httpclient.New(httpclient.Limits{Connect: quick, Request: 200 * time.Millisecond})

	took, err := get(t, client, srv.URL)

	wantLimit(t, err, "HTTP_REQUEST_TIMEOUT", 200*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want it to wrap context.DeadlineExceeded", err)
	}
	if took < 200*time.Millisecond || took > time.Second {
		t.Errorf("gave up after %s, want about 200 ms", took)
	}
}

func TestTheRequestLimitIsExactlyWhereAnAnswerStopsBeingAccepted(t *testing.T) {
	t.Parallel()
	const limit = 400 * time.Millisecond
	slow := func(delay time.Duration) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(delay):
				_, _ = io.WriteString(w, "ok")
			case <-r.Context().Done():
			}
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	client := httpclient.New(httpclient.Limits{Connect: quick, Request: limit})

	// The timer margin of a loaded machine is why the two sides are 250 ms
	// away from the limit, not on it.
	if _, err := get(t, client, slow(limit-250*time.Millisecond).URL); err != nil {
		t.Errorf("an answer %s before the limit: %v, want it accepted", 250*time.Millisecond, err)
	}
	_, err := get(t, client, slow(limit+250*time.Millisecond).URL)
	wantLimit(t, err, "HTTP_REQUEST_TIMEOUT", limit)
}

func TestABodyThatNeverEndsIsBoundedToo(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "a start")
		w.(http.Flusher).Flush() // the headers and a start are there; the rest never comes
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	client := httpclient.New(httpclient.Limits{Connect: quick, Request: 200 * time.Millisecond})

	took, err := get(t, client, srv.URL)

	wantLimit(t, err, "HTTP_REQUEST_TIMEOUT", 200*time.Millisecond)
	if took > time.Second {
		t.Errorf("gave up after %s, want about 200 ms", took)
	}
}

// The limit is on the whole call: a partner that sends a byte at a time, each
// sooner than the limit, is given up on too.
func TestABodyThatTricklesIsBoundedToo(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for {
			if _, err := io.WriteString(w, "."); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-time.After(20 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	client := httpclient.New(httpclient.Limits{Connect: quick, Request: 300 * time.Millisecond})

	took, err := get(t, client, srv.URL)

	wantLimit(t, err, "HTTP_REQUEST_TIMEOUT", 300*time.Millisecond)
	if took > time.Second {
		t.Errorf("gave up after %s, want about 300 ms", took)
	}
}

// A redirect is part of the call: two hops of 250 ms each fit a limit of 400 ms
// one by one, not together.
func TestTheRequestLimitCountsTheRedirectsOfTheCall(t *testing.T) {
	t.Parallel()
	last := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(250 * time.Millisecond):
			_, _ = io.WriteString(w, "ok")
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(last.Close)
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(250 * time.Millisecond):
			http.Redirect(w, r, last.URL, http.StatusTemporaryRedirect)
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(first.Close)
	client := httpclient.New(httpclient.Limits{Connect: quick, Request: 400 * time.Millisecond})

	if _, err := get(t, client, last.URL); err != nil {
		t.Errorf("the last hop alone: %v, want it accepted", err)
	}
	_, err := get(t, client, first.URL)
	wantLimit(t, err, "HTTP_REQUEST_TIMEOUT", 400*time.Millisecond)
}

func TestExplainLeavesAlone(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(srv.Close)
	limited := httpclient.New(httpclient.Limits{Connect: quick, Request: 5 * time.Second})

	t.Run("no error", func(t *testing.T) {
		if err := httpclient.Explain(t.Context(), limited, nil); err != nil {
			t.Errorf("Explain(nil) = %v, want nil", err)
		}
	})
	t.Run("a deadline of the caller, shorter than the limit", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		_, err := limited.Do(req)
		got := httpclient.Explain(ctx, limited, err)
		var limit *httpclient.LimitError
		if errors.As(got, &limit) || !errors.Is(got, context.DeadlineExceeded) {
			t.Errorf("Explain() = %v, want the caller's deadline, not a limit of the client", got)
		}
	})
	t.Run("a cancelled caller", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(50*time.Millisecond, cancel)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		_, err := limited.Do(req)
		var limit *httpclient.LimitError
		if got := httpclient.Explain(ctx, limited, err); errors.As(got, &limit) || !errors.Is(got, context.Canceled) {
			t.Errorf("Explain() = %v, want the cancellation", got)
		}
	})
	t.Run("a limit of the client kept only as text", func(t *testing.T) {
		// golang.org/x/oauth2 reports an unreadable body this way.
		stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}))
		t.Cleanup(stub.Close)
		short := httpclient.New(httpclient.Limits{Connect: quick, Request: 100 * time.Millisecond})
		res, err := short.Get(stub.URL) //nolint:noctx // a test of the limit
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(res.Body)
		_ = res.Body.Close()
		wantLimit(t, httpclient.Explain(t.Context(), short, errors.New("cannot fetch: "+err.Error())), "HTTP_REQUEST_TIMEOUT", 100*time.Millisecond)
	})
	t.Run("an error that only mentions a timeout", func(t *testing.T) {
		var limit *httpclient.LimitError
		if got := httpclient.Explain(t.Context(), limited, errors.New("the partner answered: timeout")); errors.As(got, &limit) {
			t.Errorf("Explain() = %v, want the error as it is", got)
		}
	})
	t.Run("a refused connection", func(t *testing.T) {
		dead := httptest.NewServer(http.NotFoundHandler())
		url := dead.URL
		dead.Close()
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		_, err := limited.Do(req)
		var limit *httpclient.LimitError
		if err == nil || errors.As(httpclient.Explain(t.Context(), limited, err), &limit) {
			t.Errorf("Explain() of %v is a limit, want the error as it is", err)
		}
	})
	t.Run("a client that has no limit", func(t *testing.T) {
		client := &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 50 * time.Millisecond}}
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
		_, err := client.Do(req)
		var limit *httpclient.LimitError
		if err == nil || errors.As(httpclient.Explain(t.Context(), client, err), &limit) {
			t.Errorf("Explain() of %v is a limit of the shared client, want the error as it is", err)
		}
	})
}

func TestNoRedirectSharesTheLimitsAndAnswersTheRedirectItself(t *testing.T) {
	t.Parallel()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "target") }))
	t.Cleanup(target.Close)
	srv := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	t.Cleanup(srv.Close)
	client := httpclient.New(httpclient.Defaults)
	plain := httpclient.NoRedirect(client)

	res, err := plain.Get(srv.URL) //nolint:noctx // a test of the redirect policy
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("status = %d, want the 307 itself", res.StatusCode)
	}
	if plain.Timeout != client.Timeout || plain.Transport != client.Transport {
		t.Errorf("NoRedirect changed the limits: timeout %s and transport shared %v", plain.Timeout, plain.Transport == client.Transport)
	}
	if res, err := client.Get(srv.URL); err != nil || res.StatusCode != http.StatusOK { //nolint:noctx // as above
		t.Errorf("the shared client itself: %v, %v; want it to follow the redirect", res, err)
	} else {
		_ = res.Body.Close()
	}
}

func TestWithoutAddressKeepsTheCauseAndDropsTheAddress(t *testing.T) {
	t.Parallel()
	const secret = "webhook-token-1234"
	// Nothing listens on port 1: the call fails, and net/http names the address.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:1/webhooks/42/"+secret, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err == nil {
		_ = res.Body.Close()
		t.Fatal("the call to a closed port succeeded")
	}
	if !strings.Contains(err.Error(), secret) {
		t.Fatalf("the error of net/http no longer holds the address (%q): the test proves nothing", err)
	}
	got := httpclient.WithoutAddress(err)
	if strings.Contains(got.Error(), secret) {
		t.Errorf("WithoutAddress() = %q, it holds the address", got)
	}
	if !errors.Is(got, syscall.ECONNREFUSED) {
		t.Errorf("WithoutAddress() = %q, the cause (connection refused) is lost", got)
	}
	plain := errors.New("plain")
	if got := httpclient.WithoutAddress(plain); got != plain {
		t.Errorf("WithoutAddress(plain) = %v, want it unchanged", got)
	}
	if got := httpclient.WithoutAddress(nil); got != nil {
		t.Errorf("WithoutAddress(nil) = %v, want nil", got)
	}
}

func TestReadAnswerKeepsTheFirstBytesUpToItsLimit(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "0123456789") }))
	t.Cleanup(srv.Close)
	client := httpclient.New(httpclient.Defaults)
	for limit, want := range map[int64]string{0: "", 1: "0", 9: "012345678", 10: "0123456789", 11: "0123456789"} {
		res, err := client.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		got, err := httpclient.ReadAnswer(t.Context(), client, res, limit)
		_ = res.Body.Close()
		if err != nil || string(got) != want {
			t.Errorf("limit %d: ReadAnswer() = %q, %v; want %q", limit, got, err, want)
		}
	}
}

// A body that stops coming is the request limit of the client, named as such.
func TestReadAnswerNamesTheLimitOfABodyThatNeverEnds(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "start")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	client := httpclient.New(httpclient.Limits{Connect: quick, Request: 200 * time.Millisecond})
	res, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	got, err := httpclient.ReadAnswer(t.Context(), client, res, 1<<10)

	wantLimit(t, err, "HTTP_REQUEST_TIMEOUT", 200*time.Millisecond)
	if got != nil {
		t.Errorf("ReadAnswer() = %q with its error, want nothing", got)
	}
}
