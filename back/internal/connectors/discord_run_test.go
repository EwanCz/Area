package connectors

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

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
