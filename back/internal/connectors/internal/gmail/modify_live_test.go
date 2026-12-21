package gmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/node"
)

// TestModifyEmailAgainstARealMailbox is the trial of gmail.modify_email on a
// real mailbox. It runs only when GMAIL_LIVE_ACCESS_TOKEN is set, to an access
// token that holds the scopes gmail.send and gmail.modify. It sends an email to
// the mailbox of the token, finds it with the real trigger, creates a label,
// runs the reaction twice, then reads the email back. The label is deleted and
// the email put in the trash when it ends.
func TestModifyEmailAgainstARealMailbox(t *testing.T) {
	token := os.Getenv("GMAIL_LIVE_ACCESS_TOKEN")
	if token == "" {
		t.Skip("GMAIL_LIVE_ACCESS_TOKEN is not set")
	}
	ctx := t.Context()
	client := &http.Client{Timeout: 15 * time.Second}
	in := node.Input{
		HTTP:  client,
		Token: func(context.Context) (string, error) { return token, nil },
	}
	account, id := liveOwnEmail(t, in, token)
	t.Logf("account %q, email %s found by the trigger", account, id)
	t.Cleanup(func() { liveRequest(t, in, token, http.MethodPost, "/messages/"+url.PathEscape(id)+"/trash", nil) })

	name := fmt.Sprintf("AREA live %d", time.Now().UnixNano())
	var label struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(liveRequest(t, in, token, http.MethodPost, "/labels", map[string]string{"name": name}), &label); err != nil || label.ID == "" {
		t.Fatalf("the label was not created: %v", err)
	}
	t.Cleanup(func() { liveRequest(t, in, token, http.MethodDelete, "/labels/"+label.ID, nil) })
	t.Logf("label %q has the id %q", name, label.ID)

	reaction := NewModifyEmail()
	before := liveLabels(t, in, token, id)
	if !slices.Contains(before, "UNREAD") {
		t.Fatalf("labels before = %v, want the email unread", before)
	}
	for run := 1; run <= 2; run++ {
		in.Params = node.Values{keyMessageID: id, paramAddLabel: name, paramMarkAsRead: true}
		out, err := reaction.Execute(ctx, in)
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		labels := liveLabels(t, in, token, id)
		t.Logf("run %d published %v; the mailbox holds %v", run, out, labels)
		if !slices.Contains(labels, label.ID) || slices.Contains(labels, "UNREAD") {
			t.Errorf("run %d: labels = %v, want %s and not UNREAD", run, labels, label.ID)
		}
	}

	// A label that does not exist: the step fails and the email stays as it is.
	in.Params = node.Values{keyMessageID: id, paramAddLabel: name + " missing", paramMarkAsRead: true}
	if _, err := reaction.Execute(ctx, in); !errors.Is(err, errLabelNotFound) {
		t.Errorf("a missing label: error = %v, want errLabelNotFound", err)
	}

	// An email that does not exist, with the shape and the range of a real id
	// (Gmail answers 400 to an id outside the range, such as ffffffffffffffff).
	in.Params = node.Values{keyMessageID: id[:len(id)-3] + "000", paramMarkAsRead: true}
	_, err := reaction.Execute(ctx, in)
	t.Logf("an email that does not exist: %v", err)
	if !errors.Is(err, errMessageNotFound) {
		t.Errorf("a missing email: error = %v, want errMessageNotFound", err)
	}
}

// liveLabels reads the ids of the labels of one email.
func liveLabels(t *testing.T, in node.Input, token, id string) []string {
	t.Helper()
	var m struct {
		LabelIDs []string `json:"labelIds"`
	}
	if err := json.Unmarshal(liveRequest(t, in, token, http.MethodGet, "/messages/"+url.PathEscape(id)+"?format=minimal", nil), &m); err != nil {
		t.Fatal(err)
	}
	return m.LabelIDs
}

// liveRequest calls the real API and returns its answer. A DELETE answers 204
// with no body, which call refuses, so it is sent without it.
func liveRequest(t *testing.T, in node.Input, token, method, path string, body any) []byte {
	t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(context.Background(), method, defaultBaseURL+path, &payload)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if method == http.MethodDelete {
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := in.HTTP.Do(req)
		if err != nil {
			t.Errorf("%s %s: %v", method, path, err)
			return nil
		}
		_ = res.Body.Close()
		return nil
	}
	answer, err := call(context.Background(), in.HTTP, token, req)
	if err != nil {
		t.Errorf("%s %s: %v", method, path, err)
	}
	return answer
}

// liveOwnEmail sends an email to the mailbox of the token and returns the
// account and the id of the copy the real trigger finds.
func liveOwnEmail(t *testing.T, in node.Input, token string) (account, id string) {
	t.Helper()
	ctx := t.Context()
	marker := fmt.Sprintf("AREA live modify %d", time.Now().UnixNano())
	trigger := NewEmailReceived()
	in.Params = node.Values{paramQuery: fmt.Sprintf("subject:%q", marker)}
	account, err := trigger.account(ctx, in)
	if err != nil {
		t.Fatalf("the profile of the token: %v", err)
	}
	watch, err := trigger.Watch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	liveSend(t, in, account, marker, "")
	var found node.PollResult
	for range 15 {
		if found, err = trigger.Poll(ctx, in, watch, time.Now().Add(-5*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if len(found.Occurrences) == 1 {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if len(found.Occurrences) != 1 {
		t.Fatalf("the trigger found %d emails, want the one that was sent", len(found.Occurrences))
	}
	return account, fmt.Sprint(found.Occurrences[0].Data[keyMessageID])
}

func liveInput(token string) node.Input {
	return node.Input{
		HTTP:  &http.Client{Timeout: 15 * time.Second},
		Token: func(context.Context) (string, error) { return token, nil },
	}
}

// TestModifyEmailOfAnEmailDeletedForGoodAgainstARealMailbox runs only when
// GMAIL_LIVE_FULL_TOKEN is set, to an access token with the scope
// https://mail.google.com/, the only one that lets a client delete an email for
// good. The app never asks for it: the token is used here to delete the email
// the reaction is then asked to modify.
func TestModifyEmailOfAnEmailDeletedForGoodAgainstARealMailbox(t *testing.T) {
	token := os.Getenv("GMAIL_LIVE_FULL_TOKEN")
	if token == "" {
		t.Skip("GMAIL_LIVE_FULL_TOKEN is not set")
	}
	in := liveInput(token)
	_, id := liveOwnEmail(t, in, token)
	liveRequest(t, in, token, http.MethodDelete, "/messages/"+url.PathEscape(id), nil)
	in.Params = node.Values{keyMessageID: id, paramMarkAsRead: true}
	_, err := NewModifyEmail().Execute(t.Context(), in)
	t.Logf("an email deleted for good: %v", err)
	if !errors.Is(err, errMessageNotFound) {
		t.Errorf("error = %v, want errMessageNotFound", err)
	}
}

// TestModifyEmailWithTheScopesOfBeforeAgainstARealMailbox runs only when
// GMAIL_LIVE_OLD_SCOPE_TOKEN is set, to an access token with gmail.send and
// gmail.readonly, what the app asked before gmail.modify: the token of a user
// who did not reconnect. The email it sends stays in the mailbox, because this
// token cannot trash it.
func TestModifyEmailWithTheScopesOfBeforeAgainstARealMailbox(t *testing.T) {
	token := os.Getenv("GMAIL_LIVE_OLD_SCOPE_TOKEN")
	if token == "" {
		t.Skip("GMAIL_LIVE_OLD_SCOPE_TOKEN is not set")
	}
	in := liveInput(token)
	_, id := liveOwnEmail(t, in, token)
	in.Params = node.Values{keyMessageID: id, paramMarkAsRead: true}
	_, err := NewModifyEmail().Execute(t.Context(), in)
	t.Logf("with the scopes of before: %v", err)
	if err == nil {
		t.Fatal("the step succeeded, want a failure: the token cannot modify")
	}
	if got := liveLabels(t, in, token, id); !slices.Contains(got, "UNREAD") {
		t.Errorf("labels = %v, want the email still unread", got)
	}
}
