package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/polls"
	"github.com/EwanCz/Area/back/internal/workflows"
)

// gmailAnswers is the Gmail of these tests: a client whose transport answers
// the three calls of the trigger for the token "tok-bob" and fails the test on
// any other call, so the trigger needs no address of its own.
type gmailAnswers func(*http.Request) (*http.Response, error)

func (g gmailAnswers) RoundTrip(r *http.Request) (*http.Response, error) { return g(r) }

func gmailClient(t *testing.T) *http.Client {
	t.Helper()
	body := func(s string) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(s)), Header: http.Header{}}, nil
	}
	return &http.Client{Transport: gmailAnswers(func(r *http.Request) (*http.Response, error) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok-bob" {
			t.Errorf("Gmail was called with Authorization %q, want the token of the owner of the workflow", got)
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/profile"):
			return body(`{"emailAddress":"bob@x.y"}`)
		case strings.HasSuffix(r.URL.Path, "/messages"):
			return body(`{"messages":[{"id":"g1"}]}`)
		case strings.HasSuffix(r.URL.Path, "/messages/g1"):
			return body(`{"id":"g1","snippet":"hello","internalDate":"1700000000000","payload":{"headers":[{"name":"From","value":"a@b.c"},{"name":"Subject","value":"Invoice"}]}}`)
		}
		t.Errorf("Gmail was called at %s, which the trigger never calls", r.URL.Path)
		return nil, http.ErrNotSupported
	})}
}

// The poll of a real Gmail trigger, built by the registry of the build and
// called the way the worker calls it: the other poll tests use a fake trigger
// that never touches the client, and a worker that gave the trigger no client
// panicked only here.
func TestAPollOfTheRealGmailTriggerReadsTheMailboxWithTheSharedClient(t *testing.T) {
	f := newPollFixture(t)
	reg, err := connectors.Registry()
	if err != nil {
		t.Fatal(err)
	}
	client := gmailClient(t)
	f.worker.registry, f.worker.http = reg, client
	user := dbtest.User(t, f.db, "bob")
	f.worker.tokens = func(_ context.Context, u uuid.UUID, service string) (string, error) {
		if u != user || service != "gmail" {
			t.Errorf("token asked for user %s and service %q, want the owner and gmail", u, service)
		}
		return "tok-bob", nil
	}

	trigger, err := reg.Node("gmail.email_received")
	if err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"query": "from:billing"}
	wf := workflows.Workflow{UserID: user, Name: "bob", Definition: workflows.Definition{
		Trigger: workflows.Step{ID: "trigger", Type: "gmail.email_received", Params: params},
	}}
	in, err := triggerInput(reg, f.worker.tokens, client, trigger, wf, f.worker.logger)
	if err != nil {
		t.Fatal(err)
	}
	watch, err := trigger.(node.Watcher).Watch(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.worker.workflows.Create(t.Context(), &wf); err != nil {
		t.Fatal(err)
	}
	stored, err := f.worker.workflows.Get(t.Context(), user, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.worker.workflows.Enable(t.Context(), stored, &workflows.Source{Service: "gmail", Watch: watch, Polled: true}); err != nil {
		t.Fatal(err)
	}

	if err := f.worker.Work(t.Context(), job(polls.Args{Service: "gmail", Subscription: watch.Subscription})); err != nil {
		t.Fatal(err)
	}

	var got []events.Event
	if err := f.db.Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ProviderID != "g1" || got[0].Data["subject"] != "Invoice" || got[0].Data["from"] != "a@b.c" {
		t.Errorf("events = %+v, want the one message Gmail listed, with its subject and sender", got)
	}
}
