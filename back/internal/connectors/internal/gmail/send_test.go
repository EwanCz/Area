package gmail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

const testToken = "access-x"

func TestSendEmailKeepsTheNodeContract(t *testing.T) {
	nodetest.Conformance(t, NewSendEmail())
}

func TestSendEmailValidate(t *testing.T) {
	cases := map[string]struct {
		params node.Values
		want   []node.FieldError
	}{
		"nothing given": {node.Values{}, []node.FieldError{
			{Param: "subject", Message: "is required"}, {Param: "to", Message: "is required"},
		}},
		"to and subject only":              {node.Values{"to": "a@b.c", "subject": "Hi"}, nil},
		"a name and an address":            {node.Values{"to": "Bob <a@b.c>", "subject": "Hi", "body": "x"}, nil},
		"references":                       {node.Values{"to": "{{ trigger.email }}", "subject": "{{ trigger.title }}"}, nil},
		"null body":                        {node.Values{"to": "a@b.c", "subject": "Hi", "body": nil}, nil},
		"a number for to":                  {node.Values{"to": 3.0, "subject": "Hi"}, []node.FieldError{{Param: "to", Message: "is a number, must be a string"}}},
		"a boolean for body":               {node.Values{"to": "a@b.c", "subject": "Hi", "body": true}, []node.FieldError{{Param: "body", Message: "is a boolean, must be a string"}}},
		"a header after the address":       {node.Values{"to": "a@b.c\r\nBcc: x@y.z", "subject": "Hi"}, []node.FieldError{{Param: "to", Message: "is not one email address"}}},
		"two addresses":                    {node.Values{"to": "a@b.c, d@e.f", "subject": "Hi"}, []node.FieldError{{Param: "to", Message: "is not one email address"}}},
		"no address":                       {node.Values{"to": "not an address", "subject": "Hi"}, []node.FieldError{{Param: "to", Message: "is not one email address"}}},
		"opened but no reference":          {node.Values{"to": "a{{b", "subject": "Hi"}, []node.FieldError{{Param: "to", Message: "is not one email address"}}},
		"a line feed in the subject":       {node.Values{"to": "a@b.c", "subject": "a\nb"}, []node.FieldError{{Param: "subject", Message: "is one line; it holds a line break"}}},
		"a carriage return in the subject": {node.Values{"to": "a@b.c", "subject": "a\rb"}, []node.FieldError{{Param: "subject", Message: "is one line; it holds a line break"}}},
		// The line break is typed by the user, not substituted: they can fix it.
		"a line break next to a reference": {node.Values{"to": "a@b.c", "subject": "{{ trigger.title }}\nBcc: x@y.z"}, []node.FieldError{{Param: "subject", Message: "is one line; it holds a line break"}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := NewSendEmail().Validate(c.params); !slices.Equal(got, c.want) {
				t.Errorf("Validate() = %v, want %v", got, c.want)
			}
		})
	}
}

// fakeGmail records every request and answers status and body.
type fakeGmail struct {
	server   *httptest.Server
	requests []recorded
}

type recorded struct {
	method, auth, query, contentType string
	body                             map[string]any
}

func newFakeGmail(t *testing.T, status int, answer string) *fakeGmail {
	t.Helper()
	f := &fakeGmail{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recorded{method: r.Method, auth: r.Header.Get("Authorization"), query: r.URL.RawQuery, contentType: r.Header.Get("Content-Type")}
		_ = json.NewDecoder(r.Body).Decode(&rec.body)
		f.requests = append(f.requests, rec)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeGmail) node() SendEmail { return SendEmail{endpoint: f.server.URL} }

// raw decodes the raw message of the only request Gmail received.
func (f *fakeGmail) raw(t *testing.T) []byte {
	t.Helper()
	if len(f.requests) != 1 {
		t.Fatalf("Gmail received %d requests, want 1", len(f.requests))
	}
	raw, _ := f.requests[0].body["raw"].(string)
	decoded, err := base64.URLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("raw is not base64url: %v", err)
	}
	return decoded
}

// sent parses the message of the only request Gmail received.
func (f *fakeGmail) sent(t *testing.T) *mail.Message {
	t.Helper()
	m, err := mail.ReadMessage(bytes.NewReader(f.raw(t)))
	if err != nil {
		t.Fatalf("raw is not a message: %v", err)
	}
	return m
}

func input(params node.Values) node.Input {
	return node.Input{
		Params: params,
		HTTP:   &http.Client{Timeout: 5 * time.Second},
		Token:  func(context.Context) (string, error) { return testToken, nil },
	}
}

func decodedSubject(t *testing.T, m *mail.Message) string {
	t.Helper()
	s, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("the subject does not decode: %v", err)
	}
	return s
}

func TestSendEmailSendsTheMessageBuiltFromItsParameters(t *testing.T) {
	gmail := newFakeGmail(t, http.StatusOK, `{"id":"18c2f0a1b2","threadId":"18c2f0a1b2","labelIds":["SENT"]}`)
	body := "Pull request opened by Zoé.\nLine two, with = and a line longer than the seventy-six characters quoted-printable allows on one line."
	out, err := gmail.node().Execute(t.Context(), input(node.Values{"to": "Bob Ü <bob@example.com>", "subject": "New PR: café", "body": body}))
	if err != nil {
		t.Fatal(err)
	}
	if got := out[keyMessageID]; got != "18c2f0a1b2" {
		t.Errorf("message_id = %v, want the id Gmail answered", got)
	}

	req := gmail.requests[0]
	if req.method != http.MethodPost || req.auth != "Bearer "+testToken || req.query != "" || req.contentType != "application/json" {
		t.Errorf("request = %s, Authorization %q, query %q, Content-Type %q; want POST, the bearer token, no query, JSON",
			req.method, req.auth, req.query, req.contentType)
	}
	if len(req.body) != 1 {
		t.Errorf("the request body holds %v, want only raw", req.body)
	}

	m := gmail.sent(t)
	to, err := m.Header.AddressList("To")
	if err != nil || len(to) != 1 || to[0].Address != "bob@example.com" || to[0].Name != "Bob Ü" {
		t.Errorf("To = %v (%v), want Bob Ü <bob@example.com>", to, err)
	}
	if got := decodedSubject(t, m); got != "New PR: café" {
		t.Errorf("Subject = %q, want the subject given", got)
	}
	if got := m.Header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q, want plain text in UTF-8", got)
	}
	if m.Header.Get("From") != "" || m.Header.Get("Bcc") != "" || m.Header.Get("Cc") != "" {
		t.Errorf("headers = %v, want no From, Cc or Bcc", m.Header)
	}
	// A line break of a text/plain body is CRLF on the wire (RFC 2046).
	want := strings.ReplaceAll(body, "\n", "\r\n")
	got, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	if err != nil || string(got) != want {
		t.Errorf("body = %q (%v), want %q", got, err, want)
	}
}

func TestSendEmailWithoutBodySendsAnEmptyOne(t *testing.T) {
	gmail := newFakeGmail(t, http.StatusOK, `{"id":"1"}`)
	if _, err := gmail.node().Execute(t.Context(), input(node.Values{"to": "a@b.c", "subject": "Hi"})); err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(gmail.sent(t).Body); len(got) != 0 {
		t.Errorf("body = %q, want empty", got)
	}
}

// A subject substituted at run time cannot be fixed by the user: its line
// breaks become spaces instead of failing the run, and never start a header.
func TestSendEmailPutsASubstitutedSubjectOnOneLine(t *testing.T) {
	gmail := newFakeGmail(t, http.StatusOK, `{"id":"1"}`)
	params := node.Values{"to": "a@b.c", "subject": "Hi\r\nBcc: evil@x.y\n\tthere"}
	if _, err := gmail.node().Execute(t.Context(), input(params)); err != nil {
		t.Fatal(err)
	}
	m := gmail.sent(t)
	if m.Header.Get("Bcc") != "" {
		t.Errorf("the message has the header Bcc: %q", m.Header.Get("Bcc"))
	}
	if got := decodedSubject(t, m); got != "Hi Bcc: evil@x.y there" {
		t.Errorf("Subject = %q, want the line breaks replaced by one space", got)
	}
}

func TestSendEmailFoldsALongSubject(t *testing.T) {
	for name, subject := range map[string]string{
		"ascii": strings.Repeat("a", 2000),
		"emoji": strings.Repeat("😀", 300),
	} {
		t.Run(name, func(t *testing.T) {
			gmail := newFakeGmail(t, http.StatusOK, `{"id":"1"}`)
			if _, err := gmail.node().Execute(t.Context(), input(node.Values{"to": "a@b.c", "subject": subject})); err != nil {
				t.Fatal(err)
			}
			lines := bufio.NewScanner(bytes.NewReader(gmail.raw(t)))
			for lines.Scan() {
				if n := len(lines.Bytes()); n > 998 {
					t.Fatalf("a line of the message is %d bytes, RFC 5322 allows 998", n)
				}
			}
			if got := decodedSubject(t, gmail.sent(t)); got != subject {
				t.Errorf("the decoded subject differs from the one given (%d bytes, want %d)", len(got), len(subject))
			}
		})
	}
}

// A recipient substituted at run time was never checked at save time.
func TestSendEmailRefusesAnInvalidRecipientBeforeCallingGmail(t *testing.T) {
	for _, to := range []string{"not an address", "a@b.c\r\nBcc: x@y.z", "a@b.c, d@e.f", ""} {
		gmail := newFakeGmail(t, http.StatusOK, `{"id":"1"}`)
		asked := false
		in := input(node.Values{"to": to, "subject": "Hi"})
		in.Token = func(context.Context) (string, error) { asked = true; return testToken, nil }
		_, err := gmail.node().Execute(t.Context(), in)
		if err == nil || !strings.Contains(err.Error(), "is not one email address") || len(gmail.requests) != 0 || asked {
			t.Errorf("to %q: err = %v, %d requests, token asked %v; want the address refused before any call", to, err, len(gmail.requests), asked)
		}
	}
}

func TestSendEmailRefusesAParameterThatIsNotText(t *testing.T) {
	gmail := newFakeGmail(t, http.StatusOK, `{"id":"1"}`)
	_, err := gmail.node().Execute(t.Context(), input(node.Values{"to": "a@b.c", "subject": 42.0}))
	if err == nil || !strings.Contains(err.Error(), "subject: is not text") || len(gmail.requests) != 0 {
		t.Errorf("err = %v, %d requests; want the subject refused before any call", err, len(gmail.requests))
	}
}

func TestSendEmailFailsOnEveryAnswerButAnId(t *testing.T) {
	cases := map[string]struct {
		status int
		answer string
		want   string
	}{
		"200 without an id": {http.StatusOK, `{}`, "without the id"},
		"200 not JSON":      {http.StatusOK, `<html>`, "without the id"},
		"invalid argument": {http.StatusBadRequest,
			`{"error":{"code":400,"errors":[{"reason":"invalidArgument","message":"Invalid To header"}]}}`, "gmail answered 400 (invalidArgument)"},
		"quota reached": {http.StatusTooManyRequests,
			`{"error":{"code":429,"errors":[{"reason":"rateLimitExceeded","message":"User-rate limit exceeded (Mail sending)"}]}}`, "gmail answered 429 (rateLimitExceeded)"},
		"forbidden":     {http.StatusForbidden, `{"error":{"errors":[{"reason":"insufficientPermissions"}]}}`, "gmail answered 403 (insufficientPermissions)"},
		"no error body": {http.StatusServiceUnavailable, ``, "gmail answered 503 (no reason given)"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			gmail := newFakeGmail(t, c.status, c.answer)
			out, err := gmail.node().Execute(t.Context(), input(node.Values{"to": "a@b.c", "subject": "Hi"}))
			if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), testToken) || out != nil {
				t.Errorf("Execute() = %v, %v; want an error containing %q, without the token", out, err, c.want)
			}
			// The quota may last hours, and Gmail may have sent the email
			// anyway: the node asks once, the run fails.
			if len(gmail.requests) != 1 {
				t.Errorf("Gmail received %d requests, want 1: no retry", len(gmail.requests))
			}
		})
	}
}

func TestSendEmailKeepsABlockedConnectionVisible(t *testing.T) {
	gmail := newFakeGmail(t, http.StatusOK, `{"id":"1"}`)
	in := input(node.Values{"to": "a@b.c", "subject": "Hi"})
	in.Token = func(context.Context) (string, error) {
		return "", fmt.Errorf("gmail is broken: %w", connections.ErrBlocked)
	}
	_, err := gmail.node().Execute(t.Context(), in)
	if !errors.Is(err, connections.ErrBlocked) || len(gmail.requests) != 0 {
		t.Errorf("err = %v, %d requests; want ErrBlocked and no call", err, len(gmail.requests))
	}
}

// limited is the client of the process with limits a test can wait for.
func limited(request time.Duration) *http.Client {
	return httpclient.New(httpclient.Limits{Connect: time.Second, Request: request})
}

// wantNamedLimit fails unless err names gmail and the request limit that was
// reached, without the token.
func wantNamedLimit(t *testing.T, err error, limit string) {
	t.Helper()
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want one wrapping context.DeadlineExceeded", err)
	}
	for _, want := range []string{"gmail", "no complete answer within " + limit, "HTTP_REQUEST_TIMEOUT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not hold %q", err, want)
		}
	}
	if strings.Contains(err.Error(), testToken) {
		t.Errorf("error holds the token: %v", err)
	}
}

// The node sends through the client of its input, so the limits of the process
// bound it.
func TestSendEmailGivesUpAtTheRequestLimitOfTheSharedClient(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer slow.Close()
	defer close(release)
	in := input(node.Values{"to": "a@b.c", "subject": "Hi"})
	in.HTTP = limited(100 * time.Millisecond)
	// The context ends the test, not the node, if the node uses another client.
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	start := time.Now()
	_, err := SendEmail{endpoint: slow.URL}.Execute(ctx, in)
	wantNamedLimit(t, err, "100ms")
	if time.Since(start) > time.Second {
		t.Errorf("gave up after %v, want about 100ms", time.Since(start))
	}
}

func TestSendEmailGivesUpOnABodyThatNeverEnds(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":`))
		w.(http.Flusher).Flush()
		<-release
	}))
	defer slow.Close()
	defer close(release)
	in := input(node.Values{"to": "a@b.c", "subject": "Hi"})
	in.HTTP = limited(100 * time.Millisecond)
	_, err := SendEmail{endpoint: slow.URL}.Execute(t.Context(), in)
	wantNamedLimit(t, err, "100ms")
}

// The limit is where an answer stops being accepted: one a quarter second
// under it sends the email, one a quarter second over it fails the node.
func TestSendEmailAcceptsAnAnswerJustUnderTheLimitAndRefusesOneJustOver(t *testing.T) {
	const limit = 500 * time.Millisecond
	for name, tt := range map[string]struct {
		delay   time.Duration
		wantErr bool
	}{"just under": {limit - 250*time.Millisecond, false}, "just over": {limit + 250*time.Millisecond, true}} {
		t.Run(name, func(t *testing.T) {
			slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-time.After(tt.delay):
					_, _ = w.Write([]byte(`{"id":"m1"}`))
				case <-r.Context().Done():
				}
			}))
			defer slow.Close()
			in := input(node.Values{"to": "a@b.c", "subject": "Hi"})
			in.HTTP = limited(limit)
			_, err := SendEmail{endpoint: slow.URL}.Execute(t.Context(), in)
			if tt.wantErr {
				wantNamedLimit(t, err, "500ms")
			} else if err != nil {
				t.Errorf("an answer after %s with a limit of %s: %v, want the email sent", tt.delay, limit, err)
			}
		})
	}
}

func TestSendEmailToAnUnreachableGmailFailsWithoutTheToken(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	_, err := SendEmail{endpoint: gone.URL}.Execute(t.Context(), input(node.Values{"to": "a@b.c", "subject": "Hi"}))
	if err == nil || strings.Contains(err.Error(), testToken) {
		t.Errorf("err = %v, want an error without the token", err)
	}
}

// TestSendEmailToARealInbox sends one email through the real Gmail API. It
// runs only when GMAIL_LIVE_ACCESS_TOKEN (an access token with the gmail.send
// scope) and GMAIL_LIVE_TO (the recipient) are set.
func TestSendEmailToARealInbox(t *testing.T) {
	token, to := os.Getenv("GMAIL_LIVE_ACCESS_TOKEN"), os.Getenv("GMAIL_LIVE_TO")
	if token == "" || to == "" {
		t.Skip("GMAIL_LIVE_ACCESS_TOKEN and GMAIL_LIVE_TO are not set")
	}
	in := input(node.Values{"to": to, "subject": "AREA live test: café ✓", "body": "Sent by TestSendEmailToARealInbox."})
	in.Token = func(context.Context) (string, error) { return token, nil }
	out, err := NewSendEmail().Execute(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := out[keyMessageID].(string); id == "" {
		t.Fatalf("message_id = %v, want the id Gmail gave", out[keyMessageID])
	}
	t.Logf("sent, message_id %s", out[keyMessageID])
}
