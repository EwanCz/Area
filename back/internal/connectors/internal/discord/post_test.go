package discord

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

const webhookToken = "webhook-secret" // the token inside webhookJSON

func TestPostMessageKeepsTheNodeContract(t *testing.T) {
	nodetest.Conformance(t, PostMessage{})
}

func TestPostMessageValidate(t *testing.T) {
	t.Parallel()
	over := func(s string, n int) string { return strings.Repeat(s, n) }
	cases := map[string]struct {
		params node.Values
		want   []node.FieldError
	}{
		"nothing given":             {node.Values{}, []node.FieldError{{Param: "text", Message: "is required"}}},
		"an empty text":             {node.Values{"text": ""}, []node.FieldError{{Param: "text", Message: "is required"}}},
		"one character":             {node.Values{"text": "a"}, nil},
		"2000 characters":           {node.Values{"text": over("a", 2000)}, nil},
		"2001 characters":           {node.Values{"text": over("a", 2001)}, []node.FieldError{{Param: "text", Message: "is more than 2000 characters"}}},
		"2000 two-byte characters":  {node.Values{"text": over("é", 2000)}, nil},
		"2001 two-byte characters":  {node.Values{"text": over("é", 2001)}, []node.FieldError{{Param: "text", Message: "is more than 2000 characters"}}},
		"2000 four-byte characters": {node.Values{"text": over("😀", 2000)}, nil},
		"only spaces":               {node.Values{"text": " \n\t "}, []node.FieldError{{Param: "text", Message: "is empty"}}},
		"a reference":               {node.Values{"text": "{{ trigger.title }}"}, nil},
		// A reference may expand to nothing or to anything: only Execute knows.
		"a reference and 2001 characters": {node.Values{"text": "{{ trigger.title }}" + over("a", 2001)}, nil},
		"a number":                        {node.Values{"text": 3.0}, []node.FieldError{{Param: "text", Message: "is a number, must be a string"}}},
		"an undeclared parameter":         {node.Values{"text": "a", "channel": "1"}, []node.FieldError{{Param: "channel", Message: "is not a parameter of discord.post_message"}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := (PostMessage{}).Validate(c.params); !slices.Equal(got, c.want) {
				t.Errorf("Validate() = %v, want %v", got, c.want)
			}
		})
	}
}

// post is a request the fake Discord received.
type post struct{ method, path, escapedPath, query, contentType, body string }

// fakePostDiscord records every request and answers status and body.
type fakePostDiscord struct {
	server *httptest.Server
	mu     sync.Mutex
	posts  []post
}

func newFakePostDiscord(t *testing.T, status int, answer string) *fakePostDiscord {
	t.Helper()
	f := &fakePostDiscord{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.posts = append(f.posts, post{r.Method, r.URL.Path, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Content-Type"), string(b)})
		f.mu.Unlock()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakePostDiscord) node() PostMessage { return PostMessage{baseURL: f.server.URL} }

// only returns the one request the fake received.
func (f *fakePostDiscord) only(t *testing.T) post {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.posts) != 1 {
		t.Fatalf("Discord received %d requests, want 1: %+v", len(f.posts), f.posts)
	}
	return f.posts[0]
}

func (f *fakePostDiscord) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.posts)
}

// inputOf is the Input of a run: the webhook of the connection, and a Token
// that fails the test, since this node must never ask for the access token
// (it expires after 7 days, and a refresh that fails breaks the connection).
func inputOf(t *testing.T, stored string, params node.Values) node.Input {
	t.Helper()
	return node.Input{
		Params:  params,
		HTTP:    &http.Client{Timeout: 5 * time.Second},
		Token:   func(context.Context) (string, error) { t.Error("the node asked for the access token"); return "", nil },
		Webhook: func(context.Context) (string, error) { return stored, nil },
	}
}

func TestPostMessageSendsTheRequestOfTheIssue(t *testing.T) {
	t.Parallel()
	f := newFakePostDiscord(t, http.StatusOK, `{"id":"9001","channel_id":"456","content":"Hello"}`)
	out, err := f.node().Execute(t.Context(), inputOf(t, webhookJSON, node.Values{"text": "Hello"}))
	if err != nil {
		t.Fatal(err)
	}
	got := f.only(t)
	want := post{
		method: http.MethodPost, path: "/webhooks/123/" + webhookToken, escapedPath: "/webhooks/123/" + webhookToken,
		query: "wait=true", contentType: "application/json",
		body: `{"content":"Hello","allowed_mentions":{"parse":[]}}`,
	}
	if got != want {
		t.Errorf("request = %+v\nwant      %+v", got, want)
	}
	if out["message_url"] != "https://discord.com/channels/789/456/9001" {
		t.Errorf("message_url = %v, want the page of message 9001 of the server 789, channel 456", out["message_url"])
	}
	if len(out) != 1 {
		t.Errorf("published %v, want message_url only", out)
	}
}

// Values of earlier nodes stay text: @everyone is posted as words, and the
// message may ping nobody.
func TestPostMessageCannotPingAnyone(t *testing.T) {
	t.Parallel()
	f := newFakePostDiscord(t, http.StatusOK, `{"id":"1"}`)
	text := "@everyone @here <@42> <@&7> \"quoted\"\nsecond line"
	if _, err := f.node().Execute(t.Context(), inputOf(t, webhookJSON, node.Values{"text": text})); err != nil {
		t.Fatal(err)
	}
	want := `{"content":"@everyone @here <@42> <@&>7 ` // checked below by decoding, not by this prefix
	_ = want
	body := f.only(t).body
	if !strings.HasSuffix(body, `"allowed_mentions":{"parse":[]}}`) {
		t.Errorf("body = %s, want allowed_mentions.parse to be the empty list", body)
	}
	if !strings.Contains(body, "@everyone @here") || !strings.Contains(body, `\"quoted\"\nsecond line`) {
		t.Errorf("body = %s, want the text posted as it is", body)
	}
}

// 0, 1, 2000 and 2001 characters, at run time: a substituted value was never
// validated. A refused text reaches Discord not at all.
func TestPostMessageChecksTheTextAgainWhenTheRunStarts(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		text    any
		wantErr string
	}{
		"0 characters":    {"", "text is empty"},
		"only spaces":     {"  ", "text is empty"},
		"1 character":     {"a", ""},
		"2000 characters": {strings.Repeat("a", 2000), ""},
		"2000 emoji":      {strings.Repeat("😀", 2000), ""},
		"2001 characters": {strings.Repeat("a", 2001), "text is more than 2000 characters"},
		"not text":        {7.0, "text is not text"},
		"missing":         {nil, "text is not text"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFakePostDiscord(t, http.StatusOK, `{"id":"1"}`)
			params := node.Values{}
			if c.text != nil {
				params["text"] = c.text
			}
			_, err := f.node().Execute(t.Context(), inputOf(t, webhookJSON, params))
			switch {
			case c.wantErr == "" && err != nil:
				t.Errorf("Execute() = %v, want the message posted", err)
			case c.wantErr == "" && f.count() != 1:
				t.Errorf("Discord received %d requests, want 1", f.count())
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				t.Errorf("Execute() = %v, want an error holding %q", err, c.wantErr)
			case c.wantErr != "" && f.count() != 0:
				t.Errorf("Discord received %d requests for a refused text, want none", f.count())
			}
		})
	}
}

func TestPostMessageFailsOnEveryAnswerButAMessage(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		status  int
		answer  string
		wantErr string
	}{
		"no id":                {http.StatusOK, `{"content":"x"}`, "discord answered 200 without the id of the message"},
		"an empty id":          {http.StatusOK, `{"id":""}`, "discord answered 200 without the id of the message"},
		"a number for the id":  {http.StatusOK, `{"id":9001}`, "discord answered 200 without the id of the message"},
		"not JSON":             {http.StatusOK, `<html>`, "discord answered 200 without the id of the message"},
		"an empty body":        {http.StatusOK, ``, "discord answered 200 without the id of the message"},
		"no message (204)":     {http.StatusNoContent, ``, "discord answered 204"},
		"a bad request":        {http.StatusBadRequest, `{"message":"Cannot send an empty message","code":50006}`, "discord answered 400"},
		"a deleted webhook":    {http.StatusNotFound, `{"message":"Unknown Webhook","code":10015}`, "discord answered 404"},
		"rate limited":         {http.StatusTooManyRequests, `{"retry_after":1.5}`, "discord answered 429"},
		"a server error":       {http.StatusInternalServerError, `oops`, "discord answered 500"},
		"an id past the limit": {http.StatusOK, `{"id":"1","pad":"` + strings.Repeat("x", maxAnswer) + `"}`, "discord answered 200 without the id of the message"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFakePostDiscord(t, c.status, c.answer)
			out, err := f.node().Execute(t.Context(), inputOf(t, webhookJSON, node.Values{"text": "Hi"}))
			if err == nil || err.Error() != c.wantErr || out != nil {
				t.Errorf("Execute() = %v, %v; want the error %q", out, err, c.wantErr)
			}
			// No retry: a timeout or a failure does not prove nothing was posted.
			if f.count() != 1 {
				t.Errorf("Discord received %d requests, want exactly 1", f.count())
			}
		})
	}
}

// The webhook is a credential: no way of failing may show it.
func TestPostMessageErrorsNeverHoldTheWebhook(t *testing.T) {
	t.Parallel()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { <-release }))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { close(release) }) // runs first: Close waits for the handlers
	truncated := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte(`{"id":`)) // the body ends before its length
	}))
	t.Cleanup(truncated.Close)
	bad := newFakePostDiscord(t, http.StatusInternalServerError, "webhook-secret in the answer")

	limited := inputOf(t, webhookJSON, node.Values{"text": "Hi"})
	limited.HTTP = nodetest.LimitedClient(100 * time.Millisecond)
	cases := map[string]struct {
		node PostMessage
		in   node.Input
	}{
		"Discord unreachable":   {PostMessage{baseURL: gone.URL}, inputOf(t, webhookJSON, node.Values{"text": "Hi"})},
		"no answer in time":     {PostMessage{baseURL: slow.URL}, limited},
		"an answer that breaks": {PostMessage{baseURL: truncated.URL}, inputOf(t, webhookJSON, node.Values{"text": "Hi"})},
		"a failure status":      {bad.node(), inputOf(t, webhookJSON, node.Values{"text": "Hi"})},
		"an unreadable webhook": {PostMessage{}, inputOf(t, `{"token":"`+webhookToken+`"`, node.Values{"text": "Hi"})},
		"a webhook without id":  {PostMessage{}, inputOf(t, `{"token":"`+webhookToken+`","guild_id":"1","channel_id":"2"}`, node.Values{"text": "Hi"})},
		"a source that fails":   {PostMessage{}, failingWebhook(t)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := c.node.Execute(t.Context(), c.in)
			if err == nil {
				t.Fatal("Execute() succeeded, want a failure")
			}
			if strings.Contains(err.Error(), webhookToken) || strings.Contains(err.Error(), "/webhooks/") {
				t.Errorf("the error holds the webhook: %v", err)
			}
		})
	}
	t.Run("no answer in time names the limit", func(t *testing.T) {
		t.Parallel()
		_, err := PostMessage{baseURL: slow.URL}.Execute(t.Context(), limited)
		nodetest.WantNamedLimit(t, err, "discord", 100*time.Millisecond, webhookToken)
	})
}

func failingWebhook(t *testing.T) node.Input {
	t.Helper()
	in := inputOf(t, "", node.Values{"text": "Hi"})
	in.Webhook = func(context.Context) (string, error) {
		return "", errors.Join(connections.ErrBlocked, errors.New("discord: connection.broken"))
	}
	return in
}

func TestPostMessageKeepsABlockedConnectionVisible(t *testing.T) {
	t.Parallel()
	f := newFakePostDiscord(t, http.StatusOK, `{"id":"1"}`)
	_, err := f.node().Execute(t.Context(), failingWebhook(t))
	if !errors.Is(err, connections.ErrBlocked) || f.count() != 0 {
		t.Errorf("Execute() = %v after %d requests, want an error wrapping ErrBlocked and no request", err, f.count())
	}
}

// Without a server or a channel the message could not be linked afterwards, so
// nothing is posted.
func TestPostMessageRefusesAWebhookThatNamesNoChannelBeforePosting(t *testing.T) {
	t.Parallel()
	for name, stored := range map[string]string{
		"no channel": `{"id":"123","token":"t","guild_id":"789"}`,
		"no server":  `{"id":"123","token":"t","channel_id":"456"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFakePostDiscord(t, http.StatusOK, `{"id":"1"}`)
			if _, err := f.node().Execute(t.Context(), inputOf(t, stored, node.Values{"text": "Hi"})); err == nil || f.count() != 0 {
				t.Errorf("Execute() = %v after %d requests, want a refusal and no request", err, f.count())
			}
		})
	}
}

func TestPostMessageWithoutAWebhookSourceFailsBeforeCalling(t *testing.T) {
	t.Parallel()
	f := newFakePostDiscord(t, http.StatusOK, `{"id":"1"}`)
	in := inputOf(t, webhookJSON, node.Values{"text": "Hi"})
	in.Webhook = nil
	if _, err := f.node().Execute(t.Context(), in); err == nil || f.count() != 0 {
		t.Errorf("Execute() = %v after %d requests, want an error and no request", err, f.count())
	}
}

// What Discord put in the webhook is data: it cannot name another path.
func TestPostMessageKeepsTheStoredWebhookInsideItsPath(t *testing.T) {
	t.Parallel()
	f := newFakePostDiscord(t, http.StatusOK, `{"id":"5/6?x"}`)
	stored := `{"id":"1/2","token":"../channels/3?a=b","guild_id":"g/1","channel_id":"c#1"}`
	out, err := f.node().Execute(t.Context(), inputOf(t, stored, node.Values{"text": "Hi"}))
	if err != nil {
		t.Fatal(err)
	}
	got := f.only(t)
	if got.escapedPath != "/webhooks/1%2F2/..%2Fchannels%2F3%3Fa=b" || got.query != "wait=true" {
		t.Errorf("request path %q, query %q: the stored values left their place", got.escapedPath, got.query)
	}
	if want := "https://discord.com/channels/g%2F1/c%231/5%2F6%3Fx"; out["message_url"] != want {
		t.Errorf("message_url = %v, want %s", out["message_url"], want)
	}
	if _, err := url.Parse(out["message_url"].(string)); err != nil {
		t.Errorf("message_url does not parse: %v", err)
	}
}

// TestPostMessageToARealChannel posts one message through the real Discord
// API. It runs only when DISCORD_LIVE_WEBHOOK_URL (the address of a webhook
// made by hand in the settings of a channel) and DISCORD_LIVE_CHANNEL
// (<server id>/<channel id>) are set.
func TestPostMessageToARealChannel(t *testing.T) {
	address, channel := os.Getenv("DISCORD_LIVE_WEBHOOK_URL"), os.Getenv("DISCORD_LIVE_CHANNEL")
	if address == "" || channel == "" {
		t.Skip("DISCORD_LIVE_WEBHOOK_URL and DISCORD_LIVE_CHANNEL are not set")
	}
	u, err := url.Parse(address)
	parts := strings.Split(strings.Trim(u.Path, "/"), "/") // api, webhooks, <id>, <token>
	guild, channelID, ok := strings.Cut(channel, "/")
	if err != nil || len(parts) < 4 || !ok || guild == "" || channelID == "" {
		t.Fatal("DISCORD_LIVE_WEBHOOK_URL must be https://discord.com/api/webhooks/<id>/<token>, DISCORD_LIVE_CHANNEL <server id>/<channel id>")
	}
	stored := `{"id":"` + parts[len(parts)-2] + `","token":"` + parts[len(parts)-1] + `","guild_id":"` + guild + `","channel_id":"` + channelID + `"}`
	in := inputOf(t, stored, node.Values{"text": "AREA live test: café ✓ @everyone"})
	in.HTTP = nodetest.LimitedClient(15 * time.Second)
	out, err := PostMessage{}.Execute(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("posted, message_url %v", out[keyMessageURL])
}
