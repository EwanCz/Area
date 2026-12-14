package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/database"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/maintest"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/runs"
	"github.com/EwanCz/Area/back/internal/webhook"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// The child process runs main, or the worker of the kill test when that test
// names its folder of calls.
func TestMain(m *testing.M) {
	maintest.Run(m, func() {
		if dir := os.Getenv(envCallsDir); dir != "" {
			killableWorker(dir)
			return
		}
		main()
	})
}

func TestWorkerRefusesToStartWithARescueNotLongerThanTheJobTimeout(t *testing.T) {
	// The default timeout is 5m: an equal rescue would take a job back from a
	// worker that may still be running it.
	res := maintest.Exit(t, "WORKER_RESCUE_AFTER=5m")
	if res.ExitCode != 1 || !strings.Contains(res.Output, "WORKER_RESCUE_AFTER (5m0s) must be longer than WORKER_JOB_TIMEOUT (5m0s)") ||
		strings.Contains(res.Output, "worker started") {
		t.Fatalf("exit code %d, want 1 naming WORKER_RESCUE_AFTER; output:\n%s", res.ExitCode, res.Output)
	}
}

func TestWorkerRefusesToStartWithoutDatabaseURL(t *testing.T) {
	res := maintest.Exit(t)

	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "DATABASE_URL") {
		t.Fatalf("output should name DATABASE_URL, the variable to set:\n%s", res.Output)
	}
	if strings.Contains(res.Output, "worker started") {
		t.Fatalf("the worker started without a database:\n%s", res.Output)
	}
}

// The database tests below need a real PostgreSQL, e.g.
// TEST_DATABASE_URL=postgres://user:pw@127.0.0.1:5432/db?sslmode=disable

func TestWorkerRefusesADatabaseThatWasNeverMigrated(t *testing.T) {
	url := dbtest.NewDatabase(t, dbtest.BaseURL(t))
	res := maintest.Exit(t, "DATABASE_URL="+url)

	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "no migration history") {
		t.Fatalf("output should say the migrations were not applied:\n%s", res.Output)
	}
	if strings.Contains(res.Output, "worker started") {
		t.Fatalf("the worker started on a database that was never migrated:\n%s", res.Output)
	}
}

func TestWorkerStartsOnAMigratedDatabaseAndStopsOnSIGTERM(t *testing.T) {
	url := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))

	res := maintest.StartThenStop(t, "worker started", "DATABASE_URL="+url, "TOKEN_ENCRYPTION_KEY="+dbtest.TokenKey)

	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0; output:\n%s", res.ExitCode, res.Output)
	}
	if !strings.Contains(res.Output, "worker stopped") {
		t.Fatalf("output should end with the stop line:\n%s", res.Output)
	}
}

// hostRouter sends requests for known third-party hosts to local httptest
// servers and refuses any other host, so end-to-end tests never touch the
// network.
type hostRouter map[string]*url.URL

func (h hostRouter) RoundTrip(req *http.Request) (*http.Response, error) {
	target, ok := h[req.URL.Host]
	if !ok {
		return nil, fmt.Errorf("unexpected outbound request to %s", req.URL)
	}
	cloned := req.Clone(req.Context())
	cloned.URL.Scheme = target.Scheme
	cloned.URL.Host = target.Host
	return http.DefaultTransport.RoundTrip(cloned)
}

type sentComment struct {
	Path string
	Body string
}

type sentEmail struct {
	To      string
	Subject string
	Body    string
}

func fakeGitHubServer(t *testing.T, wantToken string, mu *sync.Mutex, comments *[]sentComment) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+wantToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"message":"Bad credentials"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/installations":
			_, _ = fmt.Fprint(w, `{"installations":[{"id":42,"account":{"login":"EwanCz"}}]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/user/installations/42/repositories":
			_, _ = fmt.Fprint(w, `{"repositories":[{"id":6001,"full_name":"EwanCz/Area"}]}`)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/repos/EwanCz/Area/issues/") && strings.HasSuffix(r.URL.Path, "/comments"):
			var payload struct {
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			*comments = append(*comments, sentComment{Path: r.URL.Path, Body: payload.Body})
			idx := len(*comments)
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"html_url":"https://github.com/EwanCz/Area/pull/7#issuecomment-%d"}`, idx)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, `{"message":"Not Found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fakeGmailServer(t *testing.T, wantToken string, mu *sync.Mutex, emails *[]sentEmail) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+wantToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"error":{"errors":[{"reason":"authError"}]}}`)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/gmail/v1/users/me/messages/send" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Raw string `json:"raw"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		raw, err := base64.URLEncoding.DecodeString(payload.Raw)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		msg, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		subject, err := (&mime.WordDecoder{}).DecodeHeader(msg.Header.Get("Subject"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		*emails = append(*emails, sentEmail{
			To:      msg.Header.Get("To"),
			Subject: subject,
			Body:    string(body),
		})
		idx := len(*emails)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"gmail-msg-%d"}`, idx)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func signGitHubWebhook(secret, deliveryID string, body []byte) http.Header {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	h := http.Header{}
	h.Set("X-GitHub-Event", "pull_request")
	h.Set("X-GitHub-Delivery", deliveryID)
	h.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	return h
}

func deliverGitHubWebhook(t *testing.T, receiver webhook.Receiver, store *events.Store, secret, deliveryID string, body []byte) bool {
	t.Helper()
	header := signGitHubWebhook(secret, deliveryID, body)
	if err := receiver.Verify(header, body); err != nil {
		t.Fatalf("Verify(%s): %v", deliveryID, err)
	}
	d, err := receiver.Parse(header, body)
	if err != nil {
		t.Fatalf("Parse(%s): %v", deliveryID, err)
	}
	created, err := store.Save(t.Context(), &events.Event{
		Service:      "github",
		Subscription: d.Subscription,
		Resource:     d.Resource,
		ProviderID:   d.ID,
		Type:         d.Type,
		Data:         d.Data,
	})
	if err != nil {
		t.Fatalf("Save(%s): %v", deliveryID, err)
	}
	return created
}

// TestMVPWorkflowRunsEndToEndFromWebhookToGmailAndGitHub proves the full MVP
// chain against PostgreSQL, River and fake GitHub/Gmail servers:
// signed GitHub pull_request webhook -> process-event -> run-workflow ->
// core.condition (base_branch == "main") -> gmail.send_email +
// github.comment_pull_request, with {{ trigger.* }} substitution, duplicate
// delivery deduplication, and the untaken branch calling neither reaction.
func TestMVPWorkflowRunsEndToEndFromWebhookToGmailAndGitHub(t *testing.T) {
	const (
		webhookSecret = "mvp-webhook-secret"
		githubToken   = "ghu-mvp-token"
		gmailToken    = "ya29-mvp-token"
	)
	var (
		mu       sync.Mutex
		comments []sentComment
		emails   []sentEmail
	)
	ghSrv := fakeGitHubServer(t, githubToken, &mu, &comments)
	gmSrv := fakeGmailServer(t, gmailToken, &mu, &emails)
	ghURL, err := url.Parse(ghSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	gmURL, err := url.Parse(gmSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	httpClient := &http.Client{Transport: hostRouter{
		"api.github.com":       ghURL,
		"gmail.googleapis.com": gmURL,
	}}

	dbURL := dbtest.MigratedLikeThisBuild(t, dbtest.BaseURL(t))
	db, err := database.OpenMigrated(t.Context(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbtest.Close(db) })

	getenv := func(k string) string {
		switch k {
		case "TOKEN_ENCRYPTION_KEY":
			return dbtest.TokenKey
		case "GITHUB_WEBHOOK_SECRET":
			return webhookSecret
		default:
			return ""
		}
	}

	reg, err := connectors.Registry()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := newEngine(db, reg, getenv)
	if err != nil {
		t.Fatal(err)
	}
	eng.HTTP = httpClient

	cipher, err := connections.NewCipher(dbtest.TokenKey)
	if err != nil {
		t.Fatal(err)
	}
	connStore := connections.NewStore(db, cipher)
	user := dbtest.User(t, db, "alice")
	for svc, tok := range map[string]string{"github": githubToken, "gmail": gmailToken} {
		if err := connStore.Save(t.Context(), connections.Connection{UserID: user, Service: svc, AccessToken: tok}); err != nil {
			t.Fatalf("saving %s connection: %v", svc, err)
		}
	}

	def := workflows.Definition{
		Trigger: workflows.Step{
			ID:     "trigger",
			Type:   "github.pull_request_opened",
			Params: map[string]any{"repository": "EwanCz/Area"},
		},
		Condition: &workflows.Condition{
			Step: workflows.Step{
				ID:   "cond",
				Type: "core.condition",
				Params: map[string]any{
					"left":     "{{ trigger.base_branch }}",
					"operator": "equals",
					"right":    "main",
				},
			},
			Then: []workflows.Step{
				{
					ID:   "send_email",
					Type: "gmail.send_email",
					Params: map[string]any{
						"to":      "team@example.com",
						"subject": "PR #{{ trigger.number }}: {{ trigger.title }}",
						"body":    "Opened by {{ trigger.author }}: {{ trigger.url }}",
					},
				},
				{
					ID:   "comment",
					Type: "github.comment_pull_request",
					Params: map[string]any{
						"repository": "{{ trigger.repository }}",
						"number":     "{{ trigger.number }}",
						"text":       "Thanks @{{ trigger.author }} for PR #{{ trigger.number }} on {{ trigger.base_branch }}!",
					},
				},
			},
		},
	}
	if problems := workflows.Validate(def, reg); problems != nil {
		t.Fatalf("MVP workflow rejected by Validate: %+v", problems)
	}

	wfStore := workflows.NewStore(db)
	wf := workflows.Workflow{UserID: user, Name: "MVP PR alert", Definition: def}
	if err := wfStore.Create(t.Context(), &wf); err != nil {
		t.Fatal(err)
	}
	wf, err = wfStore.Get(t.Context(), user, wf.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Enable records the watch through the real GitHub Watcher against fakeGitHub.
	trigNode, err := reg.Node(def.Trigger.Type)
	if err != nil {
		t.Fatal(err)
	}
	watcher, ok := trigNode.(node.Watcher)
	if !ok {
		t.Fatalf("%s does not implement node.Watcher", def.Trigger.Type)
	}
	watchIn, err := reg.Input(trigNode, def.Trigger.Params, httpClient, slog.New(slog.DiscardHandler), func(ctx context.Context, service string) (string, error) {
		return eng.Tokens(ctx, user, service)
	})
	if err != nil {
		t.Fatal(err)
	}
	watch, err := watcher.Watch(t.Context(), watchIn)
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	wf, err = wfStore.Enable(t.Context(), wf, &workflows.Source{Service: "github", Watch: watch})
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}

	eventStore, err := events.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	runStore, err := runs.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}

	// Start the real River worker with both process-event and run-workflow handlers.
	workers := river.NewWorkers()
	logger := slog.New(slog.DiscardHandler)
	river.AddWorker(workers, &processWorker{events: eventStore, workflows: wfStore, runs: runStore, registry: reg, tokens: eng.Tokens, http: httpClient, logger: logger})
	river.AddWorker(workers, &executeWorker{runs: runStore, workflows: wfStore, engine: eng, logger: logger})
	client, pool, err := newQueue(t.Context(), dbURL, workers, defaultTimeouts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ended, unsubscribe := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	t.Cleanup(unsubscribe)
	if err := client.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Stop(context.Background()) })

	receiver := connectors.Receivers(getenv)["github"]

	// 1. PR targeting main: condition is true -> Gmail email + GitHub comment.
	// Title intentionally contains {{ trigger.author }} to prove values are never re-substituted.
	prMain := []byte(`{"action":"opened","number":7,"installation":{"id":42},"repository":{"id":6001,"full_name":"EwanCz/Area"},` +
		`"pull_request":{"id":1001,"title":"Fix {{ trigger.author }}","html_url":"https://github.com/EwanCz/Area/pull/7","draft":false,` +
		`"user":{"login":"octocat"},"base":{"ref":"main"}}}`)
	if created := deliverGitHubWebhook(t, receiver, eventStore, webhookSecret, "deliv-1", prMain); !created {
		t.Fatal("first delivery was ignored as a duplicate")
	}
	for _, ev := range waitFor(t, ended, 2) {
		if ev.Kind != river.EventKindJobCompleted {
			t.Fatalf("job %s ended as %s, want completed", ev.Job.Kind, ev.Kind)
		}
	}

	mu.Lock()
	gotEmails := slices.Clone(emails)
	gotComments := slices.Clone(comments)
	mu.Unlock()

	if len(gotEmails) != 1 {
		t.Fatalf("sent %d emails, want 1", len(gotEmails))
	}
	wantEmail := sentEmail{
		To:      "<team@example.com>",
		Subject: "PR #7: Fix {{ trigger.author }}",
		Body:    "Opened by octocat: https://github.com/EwanCz/Area/pull/7",
	}
	if gotEmails[0] != wantEmail {
		t.Errorf("email = %+v, want %+v", gotEmails[0], wantEmail)
	}
	if len(gotComments) != 1 {
		t.Fatalf("posted %d comments, want 1", len(gotComments))
	}
	wantComment := sentComment{
		Path: "/repos/EwanCz/Area/issues/7/comments",
		Body: "Thanks @octocat for PR #7 on main!",
	}
	if gotComments[0] != wantComment {
		t.Errorf("comment = %+v, want %+v", gotComments[0], wantComment)
	}

	list, total, err := runStore.List(t.Context(), user, wf.ID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("runs = %d (total %d), want 1", len(list), total)
	}
	r := list[0]
	if r.Status != runs.StatusSucceeded || r.Error != nil {
		t.Fatalf("run status = %q err = %v, want succeeded", r.Status, r.Error)
	}
	var stepIDs []string
	for _, st := range r.Steps {
		stepIDs = append(stepIDs, st.ID)
	}
	if !slices.Equal(stepIDs, []string{"trigger", "cond", "send_email", "comment"}) {
		t.Fatalf("step ids = %v, want [trigger cond send_email comment]", stepIDs)
	}
	if got := (*r.Steps[1].Keys)[node.ResultKey]; got != true {
		t.Errorf("cond result = %#v, want true", got)
	}
	if got := (*r.Steps[2].Params)["subject"]; got != wantEmail.Subject {
		t.Errorf("send_email stored subject param = %#v, want %q", got, wantEmail.Subject)
	}
	if got := (*r.Steps[2].Keys)["message_id"]; got != "gmail-msg-1" {
		t.Errorf("send_email message_id = %#v, want gmail-msg-1", got)
	}
	if got := (*r.Steps[3].Params)["number"]; got != 7.0 {
		t.Errorf("comment stored number param = %#v, want 7.0", got)
	}
	if got := (*r.Steps[3].Params)["text"]; got != wantComment.Body {
		t.Errorf("comment stored text param = %#v, want %q", got, wantComment.Body)
	}
	if got := (*r.Steps[3].Keys)["comment_url"]; got != "https://github.com/EwanCz/Area/pull/7#issuecomment-1" {
		t.Errorf("comment comment_url = %#v, want issuecomment-1", got)
	}

	// 2. Same PR redelivered with a new delivery id: deduplicated, no second run or call.
	if created := deliverGitHubWebhook(t, receiver, eventStore, webhookSecret, "deliv-1-retry", prMain); created {
		t.Fatal("duplicate occurrence created a second event")
	}

	// 3. PR targeting develop: condition is false -> empty else branch, neither reaction runs.
	prDev := []byte(`{"action":"opened","number":8,"installation":{"id":42},"repository":{"id":6001,"full_name":"EwanCz/Area"},` +
		`"pull_request":{"id":1002,"title":"WIP","html_url":"https://github.com/EwanCz/Area/pull/8","draft":true,` +
		`"user":{"login":"octocat"},"base":{"ref":"develop"}}}`)
	if created := deliverGitHubWebhook(t, receiver, eventStore, webhookSecret, "deliv-2", prDev); !created {
		t.Fatal("second PR was ignored as a duplicate")
	}
	for _, ev := range waitFor(t, ended, 2) {
		if ev.Kind != river.EventKindJobCompleted {
			t.Fatalf("job %s ended as %s, want completed", ev.Job.Kind, ev.Kind)
		}
	}

	mu.Lock()
	emailCount, commentCount := len(emails), len(comments)
	mu.Unlock()
	if emailCount != 1 || commentCount != 1 {
		t.Errorf("after else branch: emails=%d comments=%d, want 1 and 1", emailCount, commentCount)
	}
	list, total, err = runStore.List(t.Context(), user, wf.ID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("runs = %d (total %d), want 2", len(list), total)
	}
	devRun := list[0]
	if devRun.Status != runs.StatusSucceeded || len(devRun.Steps) != 2 || devRun.Steps[1].ID != "cond" || (*devRun.Steps[1].Keys)[node.ResultKey] != false {
		t.Errorf("develop run = %+v, want succeeded with [trigger cond(false)]", devRun)
	}
}
