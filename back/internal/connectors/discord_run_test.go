package connectors

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// toFake sends every request to the server of a test, whatever its address.
type toFake struct{ to *url.URL }

func (f toFake) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = f.to.Scheme, f.to.Host
	return http.DefaultTransport.RoundTrip(req)
}

func postWorkflow(text string) workflows.Definition {
	return workflows.Definition{
		Trigger: workflows.Step{ID: "trigger", Type: "github.pull_request_opened", Params: map[string]any{"repository": "EwanCz/Area"}},
		Reactions: []workflows.Step{{ID: "node_1", Type: "discord.post_message", Params: map[string]any{
			"text": text,
		}}},
	}
}

func TestAWorkflowRefusesAMessageDiscordWouldRefuseWhenItIsSaved(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	if problems := workflows.Validate(postWorkflow("PR #{{ trigger.number }} by {{ trigger.author }}"), r); problems != nil {
		t.Errorf("problems = %v, want none", problems)
	}
	for name, text := range map[string]string{"2001 characters": strings.Repeat("a", 2001), "only spaces": "   "} {
		problems := workflows.Validate(postWorkflow(text), r)
		if len(problems) != 1 || problems[0].Step != "node_1" || problems[0].Param != "text" {
			t.Errorf("%s: problems = %v, want one on node_1.text", name, problems)
		}
	}
}

// The webhook is the credential: a connection whose 7-day access token expired
// still posts, and nothing in the run asks the provider for a new one (the
// engine has no token source, so a call to Token would fail the step).
func TestAWorkflowPostsInTheChannelOfAConnectionWhoseAccessTokenExpired(t *testing.T) {
	db := dbtest.MigratedDB(t)
	store, bob := dbtest.Connections(t, db), dbtest.User(t, db, "bob")
	expired, refresh := time.Now().Add(-8*24*time.Hour), "refresh-secret"
	webhook := `{"id":"123","token":"webhook-secret","guild_id":"789","channel_id":"456"}`
	_, err := store.Save(t.Context(), connections.Connection{
		UserID: bob, Service: "discord", AccessToken: "access-old", RefreshToken: &refresh,
		ExpiresAt: &expired, Scopes: "webhook.incoming", Webhook: &webhook,
	})
	if err != nil {
		t.Fatal(err)
	}

	var path, query, body string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, query, body = r.URL.Path, r.URL.RawQuery, string(b)
		_, _ = io.WriteString(w, `{"id":"9001"}`)
	}))
	t.Cleanup(fake.Close)
	to, _ := url.Parse(fake.URL)

	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	e := &engine.Engine{Registry: r, Webhooks: store.Webhook, HTTP: &http.Client{Transport: toFake{to}, Timeout: 5 * time.Second}}
	res := e.Run(t.Context(), bob, postWorkflow("PR by {{ trigger.author }}"), node.Values{"author": "octocat"})
	if res.Status != engine.StatusSucceeded || len(res.Steps) != 2 {
		t.Fatalf("the run is %+v, want it succeeded with two steps", res)
	}
	if got := res.Steps[1].Keys["message_url"]; got != "https://discord.com/channels/789/456/9001" {
		t.Errorf("message_url = %v, want the page of the message", got)
	}
	if path != "/api/webhooks/123/webhook-secret" || query != "wait=true" {
		t.Errorf("Discord received %s?%s, want the webhook of the connection with wait=true", path, query)
	}
	if want := `{"content":"PR by octocat","allowed_mentions":{"parse":[]}}`; body != want {
		t.Errorf("body = %s, want %s", body, want)
	}
	if err := store.Ready(t.Context(), bob, []string{"discord"}); err != nil {
		t.Errorf("Ready() = %v, want the connection to still work", err)
	}
}

// discordRun runs postWorkflow against a fake Discord answering with answers,
// in order and then the last again, for bob, who connected Discord: the real
// registry, the real store, and the engine that breaks a connection as the
// worker does. It returns the result, the store, bob, and how many requests
// Discord received.
func discordRun(t *testing.T, answers ...fakeAnswer) (engine.Result, *connections.Store, uuid.UUID, *atomic.Int32) {
	t.Helper()
	db := dbtest.MigratedDB(t)
	store, bob := dbtest.Connections(t, db), dbtest.User(t, db, "bob")
	expires, refresh := time.Now().Add(time.Hour), "refresh-secret"
	webhook := `{"id":"123","token":"webhook-secret","guild_id":"789","channel_id":"456"}`
	if _, err := store.Save(t.Context(), connections.Connection{
		UserID: bob, Service: "discord", AccessToken: "access", RefreshToken: &refresh,
		ExpiresAt: &expires, Scopes: "webhook.incoming", Webhook: &webhook,
	}); err != nil {
		t.Fatal(err)
	}
	var received atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(received.Add(1)) - 1
		a := answers[min(n, len(answers)-1)]
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.body)
	}))
	t.Cleanup(fake.Close)
	to, _ := url.Parse(fake.URL)

	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	e := &engine.Engine{
		Registry: r, Webhooks: store.Webhook, Break: store.BreakWebhook,
		HTTP: &http.Client{Transport: toFake{to}, Timeout: 5 * time.Second},
	}
	return e.Run(t.Context(), bob, postWorkflow("PR by {{ trigger.author }}"), node.Values{"author": "octocat"}), store, bob, &received
}

type fakeAnswer struct {
	status int
	body   string
}

// The rows of the table of docs/architecture/discord-post-message.md, through
// a run: what the step records, and what happens to the connection.
func TestARunRecordsWhyDiscordRefusedAPostAndBreaksTheConnectionWhenTheWebhookIsGone(t *testing.T) {
	cases := map[string]struct {
		answers    []fakeAnswer
		wantCode   string
		wantBroken string // the reason of the connection, "" while it works
		wantPosts  int32
	}{
		"429 then 200":    {[]fakeAnswer{{429, `{"retry_after":0.01}`}, {200, `{"id":"9001"}`}}, "", "", 2},
		"429 for good":    {[]fakeAnswer{{429, `{"retry_after":0}`}}, "discord.rate_limited", "", 4},
		"404, code 10015": {[]fakeAnswer{{404, `{"message":"Unknown Webhook","code":10015}`}}, connections.BrokenWebhookDeleted, connections.BrokenWebhookDeleted, 1},
		"401":             {[]fakeAnswer{{401, `{"message":"Invalid Webhook Token","code":50027}`}}, connections.BrokenWebhookRefused, connections.BrokenWebhookRefused, 1},
		"400":             {[]fakeAnswer{{400, `{"message":"Cannot send an empty message","code":50006}`}}, "discord.message_refused", "", 1},
		"500":             {[]fakeAnswer{{500, `oops`}}, "discord.outcome_unknown", "", 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			res, store, bob, posts := discordRun(t, c.answers...)
			if c.wantCode == "" {
				if res.Status != engine.StatusSucceeded {
					t.Fatalf("the run is %+v, want it succeeded", res)
				}
			} else {
				if res.Status != engine.StatusFailed || node.CodeOf(res.Steps[1].Err) != c.wantCode {
					t.Fatalf("the run is %v with the code %q, want it failed with %q", res.Status, node.CodeOf(res.Steps[1].Err), c.wantCode)
				}
				if strings.Contains(res.Err.Error(), "webhook-secret") {
					t.Errorf("the error of the run holds the token: %v", res.Err)
				}
			}
			if posts.Load() != c.wantPosts {
				t.Errorf("Discord received %d requests, want %d", posts.Load(), c.wantPosts)
			}
			list, err := store.List(t.Context(), bob)
			if err != nil || len(list) != 1 {
				t.Fatalf("List() = %v, %v; want the connection", list, err)
			}
			got := ""
			if list[0].BrokenReason != nil {
				got = *list[0].BrokenReason
			}
			if got != c.wantBroken {
				t.Errorf("the connection is broken for %q, want %q", got, c.wantBroken)
			}
		})
	}
}

// Once the connection is broken, the next runs are blocked before any node
// calls Discord: the user is shown the connection to make again, not a new
// refusal each time.
func TestAConnectionBrokenByADeletedWebhookBlocksTheNextRuns(t *testing.T) {
	res, store, bob, posts := discordRun(t, fakeAnswer{404, `{"code":10015}`})
	if res.Status != engine.StatusFailed || posts.Load() != 1 {
		t.Fatalf("first run: %v after %d requests, want a failed run after one", res.Status, posts.Load())
	}
	if err := store.Ready(t.Context(), bob, []string{"discord"}); !errors.Is(err, connections.ErrBlocked) {
		t.Fatalf("Ready() = %v, want the workflow blocked", err)
	}
}
