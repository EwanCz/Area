package gmail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/node"
)

// TestEmailReceivedAgainstARealMailbox is the trial of ADR 0011: it sends
// emails to the mailbox of the token, polls it with the real Gmail API, and
// logs what the fake mailbox of the other tests only assumes. It runs only when
// GMAIL_LIVE_ACCESS_TOKEN is set, to an access token that holds the scopes
// gmail.send and gmail.readonly. The emails it sends stay in the mailbox, with
// a subject that starts with "AREA live poll".
func TestEmailReceivedAgainstARealMailbox(t *testing.T) {
	token := os.Getenv("GMAIL_LIVE_ACCESS_TOKEN")
	if token == "" {
		t.Skip("GMAIL_LIVE_ACCESS_TOKEN is not set")
	}
	ctx := t.Context()
	marker := fmt.Sprintf("AREA live poll %d", time.Now().UnixNano())
	trigger := NewEmailReceived()
	in := node.Input{
		Params: node.Values{paramQuery: fmt.Sprintf("subject:%q", marker)},
		HTTP:   &http.Client{Timeout: 15 * time.Second},
		Token:  func(context.Context) (string, error) { return token, nil },
	}

	account, err := trigger.account(ctx, in)
	if err != nil {
		t.Fatalf("the profile of the token: %v", err)
	}
	watch, err := trigger.Watch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("account read from /profile: %q, key %q", account, watch.Subscription)

	// Three emails, then one that says it was written two days ago.
	start := time.Now()
	for i := 1; i <= 3; i++ {
		liveSend(t, in, account, fmt.Sprintf("%s #%d", marker, i), "")
	}
	pastDate := start.Add(-48 * time.Hour).UTC().Format(time.RFC1123Z)
	liveSend(t, in, account, marker+" dated", pastDate)

	// The search index may lag behind the delivery: ask again for a while.
	since := start.Add(-time.Minute)
	var res node.PollResult
	for range 15 {
		if res, err = trigger.Poll(ctx, in, watch, since); err != nil {
			t.Fatal(err)
		}
		if len(res.Occurrences) >= 4 {
			break
		}
		time.Sleep(2 * time.Second)
	}
	t.Logf("poll since %s found %d emails, complete %v", since.Format(time.RFC3339), len(res.Occurrences), res.Complete)
	if len(res.Occurrences) != 4 || !res.Complete {
		t.Fatalf("poll found %d emails (complete %v), want the 4 that were sent", len(res.Occurrences), res.Complete)
	}

	var latest, earliest time.Time
	for i, o := range res.Occurrences {
		d, err := time.Parse(time.RFC3339, fmt.Sprint(o.Data["date"]))
		if err != nil {
			t.Fatalf("date %q of %s is not RFC 3339: %v", o.Data["date"], o.ID, err)
		}
		t.Logf("result %d: id %s date %s subject %q from %q snippet %q", i, o.ID, d.Format(time.RFC3339), o.Data["subject"], o.Data["from"], o.Data["snippet"])
		if !strings.HasPrefix(fmt.Sprint(o.Data["subject"]), marker) || fmt.Sprint(o.Data["from"]) == "" || fmt.Sprint(o.Data["snippet"]) == "" {
			t.Errorf("occurrence %s = %v, want the subject, a sender and a snippet", o.ID, o.Data)
		}
		if d.Before(start.Add(-time.Minute)) || d.After(time.Now().Add(time.Minute)) {
			t.Errorf("date of %s is %s, want the time of delivery (about %s): the Date header says two days ago for one of them", o.ID, d, start.Format(time.RFC3339))
		}
		if latest.IsZero() || d.After(latest) {
			latest = d
		}
		if earliest.IsZero() || d.Before(earliest) {
			earliest = d
		}
	}

	// What after: compares. The 4th email has a Date header two days old: found
	// by the poll above, so after: reads the delivery time and not that header.
	// Around the dates, the same search with the cursor moved:
	for _, c := range []struct {
		name  string
		since time.Time
	}{
		{"the second of the latest email", latest.Truncate(time.Second)},
		{"one second after the latest email", latest.Truncate(time.Second).Add(time.Second)},
		{"the second of the earliest email", earliest.Truncate(time.Second)},
	} {
		got, err := trigger.Poll(ctx, in, watch, c.since)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("after: %s (%s) finds %d of the 4 emails", c.name, c.since.Format(time.RFC3339), len(got.Occurrences))
	}
}

// liveSend sends a plain email from account to itself through the real API,
// with a Date header when date is not empty.
func liveSend(t *testing.T, in node.Input, account, subject, date string) {
	t.Helper()
	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s\r\nTo: %s\r\nSubject: %s\r\n", account, account, subject)
	if date != "" {
		fmt.Fprintf(&msg, "Date: %s\r\n", date)
	}
	fmt.Fprintf(&msg, "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nSent by TestEmailReceivedAgainstARealMailbox.\r\n")
	body, err := json.Marshal(map[string]string{"raw": base64.RawURLEncoding.EncodeToString(msg.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, defaultBaseURL+"/messages/send", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	token, err := accessToken(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := call(context.Background(), in.HTTP, token, req); err != nil {
		t.Fatalf("sending %q: %v", subject, err)
	}
}
