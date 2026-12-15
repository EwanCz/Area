package webhooks_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes/webhooks"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
)

const (
	secret = "test secret"
	opened = `{"action":"opened","number":7,"installation":{"id":42},"repository":{"id":6001,"full_name":"EwanCz/Area"},` +
		`"pull_request":{"id":1001,"title":"Add hooks","html_url":"https://github.com/EwanCz/Area/pull/7","draft":false,` +
		`"user":{"login":"octocat"},"base":{"ref":"main"}}}`
	// the same installation and repository, an issue of the same id.
	issueOpened = `{"action":"opened","installation":{"id":42},"repository":{"id":6001,"full_name":"EwanCz/Area"},` +
		`"issue":{"id":1001,"number":9,"title":"Typo in the README","html_url":"https://github.com/EwanCz/Area/issues/9",` +
		`"user":{"login":"octocat"},"labels":[{"name":"bug"},{"name":"docs"}]}}`
	// 5 MiB, the limit openapi.yaml states.
	limit = 5242880
)

type fakeStore struct {
	saved []events.Event
	err   error
}

func (f *fakeStore) Save(ctx context.Context, e *events.Event) (bool, error) {
	if _, bounded := ctx.Deadline(); !bounded {
		return false, errors.New("Save was called without a deadline")
	}
	if f.err != nil {
		return false, f.err
	}
	f.saved = append(f.saved, *e)
	return true, nil
}

func handler(store webhooks.EventStore) http.Handler {
	receivers := connectors.Receivers(func(string) string { return secret })
	return server.NewHandler(&server.Server{Receivers: receivers, Events: store})
}

func sign(body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// deliver posts body the way GitHub does.
func deliver(h http.Handler, service, event, signature string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/"+service, body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Event", event)
	req.Header.Set("X-GitHub-Delivery", uuid.NewString())
	req.Header.Set("X-Hub-Signature-256", signature)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAValidDeliveryIsStored(t *testing.T) {
	store := &fakeStore{}
	rec := deliver(handler(store), "github", "pull_request", sign(opened), strings.NewReader(opened))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s), want 200", rec.Code, rec.Body)
	}
	want := []events.Event{{
		Service: "github", Subscription: "42", Resource: "6001", ProviderID: "1001", Type: "github.pull_request_opened",
		Data: node.Values{
			"repository": "EwanCz/Area", "number": 7.0, "title": "Add hooks", "author": "octocat", "base_branch": "main",
			"url": "https://github.com/EwanCz/Area/pull/7", "draft": false,
		},
	}}
	if !reflect.DeepEqual(store.saved, want) {
		t.Fatalf("saved %#v, want %#v", store.saved, want)
	}
}

func TestAnOpenedIssueIsStored(t *testing.T) {
	store := &fakeStore{}
	rec := deliver(handler(store), "github", "issues", sign(issueOpened), strings.NewReader(issueOpened))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s), want 200", rec.Code, rec.Body)
	}
	want := []events.Event{{
		Service: "github", Subscription: "42", Resource: "6001", ProviderID: "issue:1001", Type: "github.issue_opened",
		Data: node.Values{
			"repository": "EwanCz/Area", "number": 9.0, "title": "Typo in the README", "author": "octocat",
			"url": "https://github.com/EwanCz/Area/issues/9", "labels": "bug, docs",
		},
	}}
	if !reflect.DeepEqual(store.saved, want) {
		t.Fatalf("saved %#v, want %#v", store.saved, want)
	}
}

// body returns a JSON body of exactly size bytes.
func body(size int) string {
	return `{"zen":"` + strings.Repeat("a", size-len(`{"zen":""}`)) + `"}`
}

func TestWebhookAnswers(t *testing.T) {
	atLimit, overLimit := body(limit), body(limit+1)
	withNUL := strings.Replace(opened, "Add hooks", `Add\u0000hooks`, 1)
	issueWithNUL := strings.Replace(issueOpened, "Typo", `Ty\u0000po`, 1)
	issueEdited := strings.Replace(issueOpened, `"opened"`, `"edited"`, 1)
	issueOfAPullRequest := strings.Replace(issueOpened, `"labels"`, `"pull_request":{"url":"x"},"labels"`, 1)
	tests := []struct {
		name, service, event, signature, body string
		storeErr                              error
		want                                  int
	}{
		{name: "ping", service: "github", event: "ping", signature: sign(`{}`), body: `{}`, want: 200},
		{name: "a body at the limit", service: "github", event: "ping", signature: sign(atLimit), body: atLimit, want: 200},
		{name: "a body one byte over the limit", service: "github", event: "ping", signature: sign(overLimit), body: overLimit, want: 413},
		{name: "wrong signature", service: "github", event: "pull_request", signature: sign("other"), body: opened, want: 401},
		{name: "no signature", service: "github", event: "pull_request", body: opened, want: 401},
		{name: "unknown service", service: "gitlab", event: "pull_request", signature: sign(opened), body: opened, want: 404},
		{name: "signed but not JSON", service: "github", event: "ping", signature: sign("payload=x"), body: "payload=x", want: 400},
		{name: "U+0000 in a value", service: "github", event: "pull_request", signature: sign(withNUL), body: withNUL, want: 400},
		{name: "an issue with a wrong signature", service: "github", event: "issues", signature: sign("other"), body: issueOpened, want: 401},
		{name: "U+0000 in the title of an issue", service: "github", event: "issues", signature: sign(issueWithNUL), body: issueWithNUL, want: 400},
		{name: "an issue edited", service: "github", event: "issues", signature: sign(issueEdited), body: issueEdited, want: 200},
		{name: "a pull request seen as an issue", service: "github", event: "issues", signature: sign(issueOfAPullRequest), body: issueOfAPullRequest, want: 200},
		{name: "the store fails", service: "github", event: "pull_request", signature: sign(opened), body: opened, storeErr: errors.New("secret detail of the database"), want: 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{err: tt.storeErr}
			rec := deliver(handler(store), tt.service, tt.event, tt.signature, strings.NewReader(tt.body))

			if rec.Code != tt.want {
				t.Fatalf("status = %d (%s), want %d", rec.Code, rec.Body, tt.want)
			}
			if len(store.saved) != 0 {
				t.Fatalf("saved %v, want nothing", store.saved)
			}
			if tt.want == 200 {
				return
			}
			if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}
			var problem api.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if problem.Status != tt.want || problem.Detail == "" || strings.Contains(problem.Detail, "secret detail") {
				t.Errorf("problem = %+v, want status %d and a detail without the database error", problem, tt.want)
			}
		})
	}
}

// The reason a payload cannot be read goes to the log; the answer must not carry
// what the JSON decoder says, which names the Go types of the server.
func TestAnUnreadablePayloadIsRefusedWithoutTheDecoderError(t *testing.T) {
	body := strings.Replace(opened, `"number":7`, `"number":"7"`, 1)
	rec := deliver(handler(&fakeStore{}), "github", "pull_request", sign(body), strings.NewReader(body))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d (%s), want 400", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "pullRequestEvent") {
		t.Fatalf("the answer carries the decoder error: %s", rec.Body)
	}
}

func TestWithoutASecretTheWebhookIsNotFound(t *testing.T) {
	h := server.NewHandler(&server.Server{Receivers: connectors.Receivers(func(string) string { return "" })})
	if rec := deliver(h, "github", "ping", sign(`{}`), strings.NewReader(`{}`)); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// deliver sends a new X-GitHub-Delivery each time, which GitHub does not sign: the
// second request is a replay of the signed body, and must not be a new event.
func TestADeliveryReceivedTwiceIsStoredAndQueuedOnce(t *testing.T) {
	db := dbtest.MigratedDB(t)
	store, err := events.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	h := handler(store)

	for attempt := 1; attempt <= 2; attempt++ {
		if rec := deliver(h, "github", "pull_request", sign(opened), strings.NewReader(opened)); rec.Code != http.StatusOK {
			t.Fatalf("delivery %d: status = %d (%s), want 200", attempt, rec.Code, rec.Body)
		}
	}
	var rows, jobs int
	var resource string
	if err := db.Raw("SELECT (SELECT count(*) FROM events), (SELECT count(*) FROM river_job), (SELECT max(resource) FROM events)").Row().Scan(&rows, &jobs, &resource); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || jobs != 1 {
		t.Fatalf("events = %d, jobs = %d, want 1 and 1", rows, jobs)
	}
	if resource != "6001" { // repository.id of opened, what an enabled workflow watches
		t.Errorf("events.resource = %q, want 6001", resource)
	}
}

// An event is identified by its installation and its id, whatever its type:
// GitHub gives a pull request and an issue ids from two sequences, so the
// id 1001 of one must not hide the id 1001 of the other.
func TestAPullRequestAndAnIssueOfTheSameIDAreTwoEvents(t *testing.T) {
	db := dbtest.MigratedDB(t)
	store, err := events.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	h := handler(store)

	for _, d := range []struct{ event, body string }{
		{"pull_request", opened}, {"issues", issueOpened}, {"issues", issueOpened}, {"pull_request", opened},
	} {
		if rec := deliver(h, "github", d.event, sign(d.body), strings.NewReader(d.body)); rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d (%s), want 200", d.event, rec.Code, rec.Body)
		}
	}
	var types, jobs int
	if err := db.Raw("SELECT (SELECT count(DISTINCT type) FROM events), (SELECT count(*) FROM river_job)").Row().Scan(&types, &jobs); err != nil {
		t.Fatal(err)
	}
	if types != 2 || jobs != 2 {
		t.Fatalf("event types = %d, jobs = %d, want 2 and 2: one event of each, sent twice", types, jobs)
	}
}

// nulReceiver accepts every webhook and reports an occurrence whose resource
// holds U+0000, which no column of PostgreSQL stores.
type nulReceiver struct{}

func (nulReceiver) Verify(http.Header, []byte) error { return nil }

func (nulReceiver) Parse(http.Header, []byte) (webhook.Delivery, error) {
	return webhook.Delivery{Subscription: "s", Resource: "a\x00b", ID: "1", Type: "fake.opened"}, nil
}

func TestAResourceHoldingUPlus0000IsRefusedBeforeTheStore(t *testing.T) {
	store := &fakeStore{}
	h := server.NewHandler(&server.Server{Receivers: map[string]webhook.Receiver{"fake": nulReceiver{}}, Events: store})
	rec := deliver(h, "fake", "any", "", strings.NewReader(`{}`))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "U+0000") || len(store.saved) != 0 {
		t.Fatalf("status = %d (%s), %d saved; want 400 naming U+0000, nothing saved", rec.Code, rec.Body, len(store.saved))
	}
}
