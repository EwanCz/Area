package discord

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

// reply is one answer of the scripted Discord.
type reply struct {
	status     int
	retryAfter string // the header, when not empty
	body       string
}

func limited(body string) reply { return reply{status: http.StatusTooManyRequests, body: body} }

var created = reply{status: http.StatusOK, body: `{"id":"9001"}`}

// scriptedDiscord answers the requests it receives with the replies in order,
// then with the last one again, and counts the messages it created.
type scriptedDiscord struct {
	server  *httptest.Server
	mu      sync.Mutex
	replies []reply
	posts   []string // the text of each request received
	created int      // the 200 it answered
}

func newScriptedDiscord(t *testing.T, replies ...reply) *scriptedDiscord {
	t.Helper()
	f := &scriptedDiscord{replies: replies}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		n := len(f.posts)
		f.posts = append(f.posts, string(b))
		answer := f.replies[min(n, len(f.replies)-1)]
		if answer.status == http.StatusOK {
			f.created++
		}
		f.mu.Unlock()
		if answer.retryAfter != "" {
			w.Header().Set("Retry-After", answer.retryAfter)
		}
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *scriptedDiscord) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.posts)
}

func (f *scriptedDiscord) messages() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created
}

// sleeps is a sleep that waits for nothing and remembers how long it was asked to.
type sleeps struct {
	mu    sync.Mutex
	asked []time.Duration
}

func (s *sleeps) sleep(_ context.Context, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, d)
	return nil
}

func (s *sleeps) total() (n int, sum time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.asked {
		sum += d
	}
	return len(s.asked), sum
}

// postWith runs the node against f, with the step allowed budget for one call and
// the waits recorded instead of made.
func postWith(t *testing.T, f *scriptedDiscord, budget time.Duration, text string) (node.Values, *sleeps, error) {
	t.Helper()
	s := &sleeps{}
	in := inputOf(t, webhookJSON, node.Values{"text": text})
	in.HTTP = &http.Client{Timeout: budget}
	out, err := PostMessage{baseURL: f.server.URL, sleep: s.sleep}.Execute(t.Context(), in)
	return out, s, err
}

const budget = 15 * time.Second // the default limit of an HTTP call

func wantFailure(t *testing.T, err error, code string) {
	t.Helper()
	if got := node.CodeOf(err); err == nil || got != code {
		t.Fatalf("error = %v with code %q, want the code %q", err, got, code)
	}
}

// Row 429 of the table: a 429 proves nothing was posted, so the node waits and posts again.
func TestARateLimitedPostIsPostedAgainAfterTheWaitDiscordAsks(t *testing.T) {
	t.Parallel()
	f := newScriptedDiscord(t, limited(`{"message":"You are being rate limited.","retry_after":1.5,"global":false}`), created)
	out, s, err := postWith(t, f, budget, "Hello")
	if err != nil {
		t.Fatal(err)
	}
	if out["message_url"] != "https://discord.com/channels/789/456/9001" {
		t.Errorf("message_url = %v, want the page of the message", out["message_url"])
	}
	if n, sum := s.total(); n != 1 || sum != 1500*time.Millisecond {
		t.Errorf("waited %d times for %s, want once for 1.5s", n, sum)
	}
	if f.requests() != 2 || f.messages() != 1 {
		t.Errorf("%d requests and %d messages, want 2 requests and exactly one message", f.requests(), f.messages())
	}
	if f.posts[0] != f.posts[1] {
		t.Errorf("the second post is %s, want the first again %s", f.posts[1], f.posts[0])
	}
}

// How long to wait is read from the body (with its fraction), else from the
// header, and a value that is no number of 0 or more is no wait: the step
// fails without guessing one.
func TestTheWaitIsTheOneDiscordAsksOrTheStepFails(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		answer   reply
		wantWait time.Duration
		wantFail bool
	}{
		"the body":                             {limited(`{"retry_after":0.529}`), 529 * time.Millisecond, false},
		"the header":                           {reply{status: 429, retryAfter: "2"}, 2 * time.Second, false},
		"a header with a fraction":             {reply{status: 429, retryAfter: "0.5"}, 500 * time.Millisecond, false},
		"the body before the header":           {reply{status: 429, retryAfter: "9", body: `{"retry_after":3}`}, 3 * time.Second, false},
		"the header when the body fails":       {reply{status: 429, retryAfter: "4", body: `<html>`}, 4 * time.Second, false},
		"the header when the body is negative": {reply{status: 429, retryAfter: "4", body: `{"retry_after":-1}`}, 4 * time.Second, false},
		"zero":                                 {limited(`{"retry_after":0}`), 0, false},
		"a zero header":                        {reply{status: 429, retryAfter: "0"}, 0, false},
		"nothing":                              {limited(`{}`), 0, true},
		"an empty body and no header":          {limited(``), 0, true},
		"a negative number":                    {limited(`{"retry_after":-1}`), 0, true},
		"text in the header":                   {reply{status: 429, retryAfter: "soon"}, 0, true},
		"a negative header":                    {reply{status: 429, retryAfter: "-3"}, 0, true},
		"a header that is not a number":        {reply{status: 429, retryAfter: "NaN"}, 0, true},
		"an infinite header":                   {reply{status: 429, retryAfter: "Inf"}, 0, true},
		"a date in the header":                 {reply{status: 429, retryAfter: "Wed, 21 Oct 2026 07:28:00 GMT"}, 0, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newScriptedDiscord(t, c.answer, created)
			_, s, err := postWith(t, f, budget, "Hi")
			if c.wantFail {
				wantFailure(t, err, codeRateLimited)
				if n, _ := s.total(); n != 0 || f.requests() != 1 || f.messages() != 0 {
					t.Errorf("waited %d times, %d requests, %d messages; want no wait, one request, nothing posted", n, f.requests(), f.messages())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if n, sum := s.total(); n != 1 || sum != c.wantWait {
				t.Errorf("waited %d times for %s, want once for %s", n, sum, c.wantWait)
			}
		})
	}
}

// At most maxRetries retries: 3 rate limits then the message is posted, but a
// 4th rate limit fails the step, with nothing posted.
func TestARateLimitThatKeepsComingBackFailsAfterThreeRetries(t *testing.T) {
	t.Parallel()
	if maxRetries != 3 {
		t.Fatalf("maxRetries = %d: the documentation and the contract say 3", maxRetries)
	}
	for limits, wantOK := range map[int]bool{0: true, 1: true, 3: true, 4: false, 10: false} {
		t.Run(fmt.Sprintf("%d rate limits", limits), func(t *testing.T) {
			t.Parallel()
			replies := make([]reply, 0, limits+1)
			for range limits {
				replies = append(replies, limited(`{"retry_after":0.1}`))
			}
			f := newScriptedDiscord(t, append(replies, created)...)
			_, s, err := postWith(t, f, budget, "Hi")
			if wantOK {
				if err != nil || f.messages() != 1 || f.requests() != limits+1 {
					t.Errorf("err = %v, %d messages in %d requests; want the message posted in %d requests", err, f.messages(), f.requests(), limits+1)
				}
				return
			}
			wantFailure(t, err, codeRateLimited)
			if f.requests() != 4 || f.messages() != 0 {
				t.Errorf("%d requests and %d messages, want 4 requests (the first and three retries) and nothing posted", f.requests(), f.messages())
			}
			if n, _ := s.total(); n != 3 {
				t.Errorf("waited %d times, want 3", n)
			}
		})
	}
}

// The wait is what an HTTP call may last (15 s by default), all the waits of a
// step together: beyond it nobody waits, and the step fails.
func TestTheStepNeverWaitsMoreThanAnHTTPCall(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		asked      []string // retry_after of each 429
		wantWaits  []time.Duration
		wantFailed bool
	}{
		"exactly the bound":              {[]string{"15"}, []time.Duration{15 * time.Second}, false},
		"one millisecond over":           {[]string{"15.001"}, nil, true},
		"several minutes":                {[]string{"300"}, nil, true},
		"a number that overflows a time": {[]string{"1e300"}, nil, true},
		"two waits that fit together":    {[]string{"8", "7"}, []time.Duration{8 * time.Second, 7 * time.Second}, false},
		"two waits one millisecond over": {[]string{"8", "7.001"}, []time.Duration{8 * time.Second}, true},
		"a wait of 0 costs nothing":      {[]string{"0", "0", "15"}, []time.Duration{0, 0, 15 * time.Second}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var replies []reply
			for _, a := range c.asked {
				replies = append(replies, limited(`{"retry_after":`+a+`}`))
			}
			f := newScriptedDiscord(t, append(replies, created)...)
			_, s, err := postWith(t, f, budget, "Hi")
			if c.wantFailed {
				wantFailure(t, err, codeRateLimited)
				if f.messages() != 0 {
					t.Error("a message was posted")
				}
			} else if err != nil || f.messages() != 1 {
				t.Errorf("err = %v with %d messages, want the message posted", err, f.messages())
			}
			if fmt.Sprint(s.asked) != fmt.Sprint(c.wantWaits) {
				t.Errorf("waited %v, want %v", s.asked, c.wantWaits)
			}
		})
	}
}

// The bound is the limit of the client the engine gives: the longer the limit
// is set, the longer a step may wait, and without one it is 15 s.
func TestTheWaitFollowsTheRequestLimitOfTheClient(t *testing.T) {
	t.Parallel()
	for limit, wantOK := range map[time.Duration]bool{time.Second: false, 2 * time.Second: true, 0: true} {
		f := newScriptedDiscord(t, limited(`{"retry_after":2}`), created)
		_, _, err := postWith(t, f, limit, "Hi")
		if (err == nil) != wantOK {
			t.Errorf("a limit of %s and a wait of 2s: err = %v, want success = %v", limit, err, wantOK)
		}
	}
	f := newScriptedDiscord(t, limited(`{"retry_after":16}`), created)
	if _, _, err := postWith(t, f, 0, "Hi"); node.CodeOf(err) != codeRateLimited {
		t.Errorf("no limit set and a wait of 16s: err = %v, want the 15s default to refuse it", err)
	}
}

// The stop of the worker ends the wait; the step is then not recorded, and a
// run resumed posts again, which a 429 makes safe.
func TestTheWaitEndsWhenTheContextDoes(t *testing.T) {
	t.Parallel()
	f := newScriptedDiscord(t, limited(`{"retry_after":10}`), created)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	in := inputOf(t, webhookJSON, node.Values{"text": "Hi"})
	in.HTTP = &http.Client{Timeout: budget}
	start := time.Now()
	_, err := PostMessage{baseURL: f.server.URL}.Execute(ctx, in) // the real timer
	if !errors.Is(err, context.DeadlineExceeded) || node.CodeOf(err) != "" {
		t.Errorf("err = %v with code %q, want the deadline of the context, with no code", err, node.CodeOf(err))
	}
	if took := time.Since(start); took > 2*time.Second || f.requests() != 1 || f.messages() != 0 {
		t.Errorf("took %s, %d requests, %d messages; want the wait cut at once, one request, nothing posted", took, f.requests(), f.messages())
	}
}

// Two workflows post in the same channel at once; each is rate limited once
// and posts its own message once.
func TestTwoPostsInTheSameChannelAtOnceEachPostOnce(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	seen := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen[string(b)]++
		first := seen[string(b)] == 1
		mu.Unlock()
		if first { // each message is rate limited once
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"retry_after":0.01}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"`+fmt.Sprint(len(b))+`"}`)
	}))
	t.Cleanup(server.Close)

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, text := range []string{"first workflow", "the second one"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			in := inputOf(t, webhookJSON, node.Values{"text": text})
			in.HTTP = &http.Client{Timeout: budget}
			_, results[i] = PostMessage{baseURL: server.URL}.Execute(t.Context(), in)
		}()
	}
	wg.Wait()
	for i, err := range results {
		if err != nil {
			t.Errorf("workflow %d: %v", i, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for body, n := range seen {
		if n != 2 {
			t.Errorf("%s was received %d times, want twice: refused once, then posted once", body, n)
		}
	}
	if len(seen) != 2 {
		t.Errorf("Discord received %d different messages, want 2", len(seen))
	}
}

// Rows 404 and 401 of the table.
func TestADeletedOrRefusedWebhookIsReportedAsAConnectionFailure(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		answer   reply
		wantCode string
	}{
		"deleted (404, code 10015)":     {reply{status: 404, body: `{"message":"Unknown Webhook","code":10015}`}, connections.BrokenWebhookDeleted},
		"refused (401)":                 {reply{status: 401, body: `{"message":"Invalid Webhook Token","code":50027}`}, connections.BrokenWebhookRefused},
		"refused with no body":          {reply{status: 401}, connections.BrokenWebhookRefused},
		"another 404 (unknown channel)": {reply{status: 404, body: `{"message":"Unknown Channel","code":10003}`}, ""},
		"a 404 that is no JSON":         {reply{status: 404, body: `<html>Not Found</html>`}, ""},
		"a 404 with no code":            {reply{status: 404, body: `{"message":"Not Found"}`}, ""},
		"a 403":                         {reply{status: 403, body: `{"message":"Missing Access","code":50001}`}, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newScriptedDiscord(t, c.answer)
			_, s, err := postWith(t, f, budget, "Hi")
			if err == nil || node.CodeOf(err) != c.wantCode {
				t.Fatalf("error = %v with code %q, want the code %q", err, node.CodeOf(err), c.wantCode)
			}
			if n, _ := s.total(); n != 0 || f.requests() != 1 {
				t.Errorf("waited %d times, %d requests, want no wait and one request", n, f.requests())
			}
			if strings.Contains(err.Error(), webhookToken) {
				t.Errorf("the error holds the token: %v", err)
			}
		})
	}
}

// Row 400 of the table: the message is refused, with Discord's reason.
func TestAMessageDiscordRefusesFailsTheStepWithItsReason(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", maxReason+50)
	cases := map[string]struct {
		body       string
		wantReason string
	}{
		"empty":             {`{"message":"Cannot send an empty message","code":50006}`, "Cannot send an empty message"},
		"too long":          {`{"message":"Invalid Form Body","code":50035,"errors":{"content":{"_errors":[{"code":"BASE_TYPE_MAX_LENGTH","message":"Must be 2000 or fewer in length."}]}}}`, "Invalid Form Body: Must be 2000 or fewer in length."},
		"no reason":         {`{}`, "Discord gave no reason"},
		"not JSON":          {`<html>Bad Request</html>`, "Discord gave no reason"},
		"a long reason":     {`{"message":"` + long + `"}`, strings.Repeat("é", maxReason) + "…"},
		"exactly the bound": {`{"message":"` + strings.Repeat("é", maxReason) + `"}`, strings.Repeat("é", maxReason)},
		"the token":         {`{"message":"bad token ` + webhookToken + ` in /webhooks/123"}`, "Discord gave no reason that can be shown"},
		"the address":       {`{"message":"see /webhooks/123/x"}`, "Discord gave no reason that can be shown"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newScriptedDiscord(t, reply{status: 400, body: c.body})
			_, s, err := postWith(t, f, budget, "Hi")
			wantFailure(t, err, codeMessageRefused)
			if want := "discord: the message is refused: " + c.wantReason; err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if n, _ := s.total(); n != 0 || f.requests() != 1 {
				t.Errorf("waited %d times, %d requests, want no wait and one request", n, f.requests())
			}
		})
	}
}

// The texts Discord would refuse never reach it, and fail with the same code.
func TestAMessageTheNodeRefusesCarriesTheCodeOfARefusedMessage(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"0 characters":    "",
		"only spaces":     " \n\t ",
		"2001 characters": strings.Repeat("a", 2001),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newScriptedDiscord(t, created)
			_, _, err := postWith(t, f, budget, text)
			wantFailure(t, err, codeMessageRefused)
			if f.requests() != 0 {
				t.Errorf("Discord received %d requests, want none", f.requests())
			}
		})
	}
	for name, text := range map[string]string{"1 character": "a", "2000 characters": strings.Repeat("a", 2000)} {
		f := newScriptedDiscord(t, created)
		if _, _, err := postWith(t, f, budget, text); err != nil || f.messages() != 1 {
			t.Errorf("%s: err = %v with %d messages, want the message posted", name, err, f.messages())
		}
	}
}

// Row 5xx and timeout of the table: the outcome is unknown, so nothing is posted again.
func TestAnAnswerThatDoesNotProveTheMessageWasNotPostedIsNeverRetried(t *testing.T) {
	t.Parallel()
	// requests counts what each server below receives.
	var mu sync.Mutex
	requests := map[string]int{}
	serve := func(name string, h http.HandlerFunc) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			requests[name]++
			mu.Unlock()
			h(w, r)
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	count := func(name string) int {
		mu.Lock()
		defer mu.Unlock()
		return requests[name]
	}
	droppedURL := serve("dropped", func(w http.ResponseWriter, _ *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close() // the connection drops before any answer
	})
	brokenURL := serve("broken", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte(`{"id":`)) // a 200 whose body ends before its length
	})
	release := make(chan struct{})
	slowURL := serve("slow", func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) }) // runs first: Close waits for the handlers

	run := func(base string, client *http.Client) error {
		in := inputOf(t, webhookJSON, node.Values{"text": "Hi"})
		in.HTTP = client
		_, err := PostMessage{baseURL: base, sleep: (&sleeps{}).sleep}.Execute(t.Context(), in)
		return err
	}
	t.Run("a dropped connection", func(t *testing.T) {
		err := run(droppedURL, &http.Client{Timeout: 5 * time.Second})
		wantFailure(t, err, codeOutcomeUnknown)
		if strings.Contains(err.Error(), webhookToken) || count("dropped") != 1 {
			t.Errorf("error %q after %d requests, want no token and one request", err, count("dropped"))
		}
	})
	t.Run("an answer that breaks", func(t *testing.T) {
		err := run(brokenURL, &http.Client{Timeout: 5 * time.Second})
		wantFailure(t, err, codeOutcomeUnknown)
		if count("broken") != 1 {
			t.Errorf("%d requests, want one", count("broken"))
		}
	})
	t.Run("no answer in time", func(t *testing.T) {
		err := run(slowURL, nodetest.LimitedClient(100*time.Millisecond))
		wantFailure(t, err, codeOutcomeUnknown)
		nodetest.WantNamedLimit(t, err, "discord", 100*time.Millisecond, webhookToken)
		if count("slow") != 1 {
			t.Errorf("%d requests, want one", count("slow"))
		}
	})
	for _, status := range []int{500, 502, 503, 504, 599} {
		t.Run(fmt.Sprintf("a %d", status), func(t *testing.T) {
			f := newScriptedDiscord(t, reply{status: status, body: `oops ` + webhookToken}, created)
			_, s, err := postWith(t, f, budget, "Hi")
			wantFailure(t, err, codeOutcomeUnknown)
			if want := fmt.Sprintf("discord answered %d", status); err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if n, _ := s.total(); n != 0 || f.requests() != 1 || f.messages() != 0 {
				t.Errorf("waited %d times, %d requests, %d messages; want no wait, one request, nothing posted", n, f.requests(), f.messages())
			}
		})
	}
	t.Run("a 499 and a 600 are no server error", func(t *testing.T) {
		for _, status := range []int{499, 600} {
			f := newScriptedDiscord(t, reply{status: status})
			if _, _, err := postWith(t, f, budget, "Hi"); err == nil || node.CodeOf(err) != "" {
				t.Errorf("a %d: error = %v with code %q, want one without code", status, err, node.CodeOf(err))
			}
		}
	})
}

// No way of failing shows the token of the webhook, nor its address.
func TestNoFailureOfAPostHoldsTheWebhook(t *testing.T) {
	t.Parallel()
	echo := ` ` + webhookToken + ` https://discord.com/api/webhooks/123/` + webhookToken
	for name, answer := range map[string]reply{
		"rate limited for good":     {status: 429, body: `{"retry_after":0,"message":"` + echo + `"}`},
		"rate limited for too long": {status: 429, body: `{"retry_after":600,"message":"` + echo + `"}`},
		"deleted":                   {status: 404, body: `{"code":10015,"message":"` + echo + `"}`},
		"refused":                   {status: 401, body: `{"message":"` + echo + `"}`},
		"a refused message":         {status: 400, body: `{"message":"` + echo + `"}`},
		"a server error":            {status: 500, body: echo},
		"anything else":             {status: 418, body: echo},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newScriptedDiscord(t, answer)
			_, _, err := postWith(t, f, budget, "Hi")
			if err == nil {
				t.Fatal("Execute() succeeded, want a failure")
			}
			if strings.Contains(err.Error(), webhookToken) || strings.Contains(err.Error(), "/webhooks/") {
				t.Errorf("the error holds the webhook: %v", err)
			}
		})
	}
}

// The codes clients translate are the ones the contract lists, and the two that
// break a connection are the reasons the connections package stores.
func TestEveryCodeOfAFailureIsInTheContract(t *testing.T) {
	t.Parallel()
	contract, err := os.ReadFile("../../../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{codeRateLimited, codeMessageRefused, codeOutcomeUnknown, connections.BrokenWebhookDeleted, connections.BrokenWebhookRefused} {
		if !strings.Contains(string(contract), "`"+code+"`") {
			t.Errorf("back/openapi.yaml does not list the code %s", code)
		}
	}
	if connections.BrokenWebhookDeleted != "connection.webhook_deleted" || connections.BrokenWebhookRefused != "connection.webhook_refused" {
		t.Error("the connection codes are not the ones documented")
	}
}
