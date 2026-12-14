package gmail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
)

// email is one email of the fake mailbox.
type email struct {
	id, from, subject, snippet string
	received                   time.Time
}

// mailbox is a fake Gmail API of the user "me": it answers the profile, a
// paged search that returns every message whatever the search says (the tests
// read the search it received), and the metadata of each message.
type mailbox struct {
	server   *httptest.Server
	account  string
	messages []email
	perPage  int // at most this many ids per page, whatever maxResults asks
	gone     map[string]bool
	failList int // when not 0, the status the search answers
	failGet  int // when not 0, the status each message read answers

	mu       sync.Mutex
	searches []url.Values // the query of each search received
	reads    []url.Values // the query of each message read
	auths    []string
	profiles int
}

func newMailbox(t *testing.T, account string, messages ...email) *mailbox {
	t.Helper()
	m := &mailbox{account: account, messages: messages, perPage: 100, gone: map[string]bool{}}
	m.server = httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mailbox) trigger() EmailReceived { return EmailReceived{baseURL: m.server.URL} }

func (m *mailbox) serve(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.auths = append(m.auths, r.Header.Get("Authorization"))
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		http.Error(w, `{"error":{"errors":[{"reason":"authError"}]}}`, http.StatusUnauthorized)
		return
	}
	reply := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	failure := func(status int) {
		reply(status, map[string]any{"error": map[string]any{"errors": []map[string]string{{"reason": "rateLimitExceeded"}}}})
	}
	switch path := r.URL.Path; {
	case path == "/profile":
		m.profiles++
		reply(http.StatusOK, map[string]string{"emailAddress": m.account})
	case path == "/messages":
		m.searches = append(m.searches, r.URL.Query())
		if m.failList != 0 {
			failure(m.failList)
			return
		}
		start := 0
		if token := r.URL.Query().Get("pageToken"); token != "" {
			start, _ = strconv.Atoi(token)
		}
		end := min(start+m.perPage, len(m.messages))
		page := map[string]any{}
		var ids []map[string]string
		for _, msg := range m.messages[start:end] {
			ids = append(ids, map[string]string{"id": msg.id})
		}
		if len(ids) > 0 { // Gmail leaves "messages" out when nothing matches
			page["messages"] = ids
		}
		if end < len(m.messages) {
			page["nextPageToken"] = strconv.Itoa(end)
		}
		reply(http.StatusOK, page)
	case strings.HasPrefix(path, "/messages/"):
		m.reads = append(m.reads, r.URL.Query())
		id := strings.TrimPrefix(path, "/messages/")
		if m.failGet != 0 {
			failure(m.failGet)
			return
		}
		for _, msg := range m.messages {
			if msg.id != id {
				continue
			}
			if m.gone[id] {
				break
			}
			headers := []map[string]string{{"name": "from", "value": msg.from}, {"name": "SUBJECT", "value": msg.subject}}
			if msg.subject == "" {
				headers = headers[:1] // Gmail leaves a header out when the message has none
			}
			reply(http.StatusOK, map[string]any{
				"id": msg.id, "snippet": msg.snippet, "internalDate": strconv.FormatInt(msg.received.UnixMilli(), 10),
				"payload": map[string]any{"headers": headers},
			})
			return
		}
		failure(http.StatusNotFound)
	default:
		http.NotFound(w, r)
	}
}

// numbered returns n messages m1..mn received one minute apart.
func numbered(n int) []email {
	out := make([]email, n)
	for i := range out {
		out[i] = email{id: fmt.Sprintf("m%d", i+1), from: "a@b.c", subject: "s", received: time.Date(2026, 12, 14, 10, i, 0, 0, time.UTC)}
	}
	return out
}

var someSearch = node.Values{paramQuery: "from:billing has:attachment"}

// watchOf returns what Watch records for params on the account of the mailbox.
func watchOf(t *testing.T, m *mailbox, params node.Values) node.Watch {
	t.Helper()
	w, err := m.trigger().Watch(context.Background(), input(params))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestEmailReceivedKeepsTheNodeContract(t *testing.T) {
	nodetest.Conformance(t, NewEmailReceived())
}

func TestEmailReceivedIsATriggerFoundByPollingThatPublishesFiveKeys(t *testing.T) {
	d := NewEmailReceived().Definition()
	if d.Type != "gmail.email_received" || d.Kind != node.KindAction || d.Detection != node.DetectionPolling {
		t.Errorf("definition = %+v", d)
	}
	if got, want := strings.Join(d.Keys, ","), "date,from,message_id,snippet,subject"; got != want {
		t.Errorf("keys = %s, want %s", got, want)
	}
	if _, ok := any(NewEmailReceived()).(node.Poller); !ok {
		t.Error("the trigger is not a node.Poller")
	}
}

func TestEmailReceivedValidate(t *testing.T) {
	exactly := strings.Repeat("é", maxQueryRunes) // multi-byte: counted in characters
	for name, tc := range map[string]struct {
		params node.Values
		want   string // "" accepts; otherwise the message the query is refused with
	}{
		"a search":                        {node.Values{paramQuery: "from:a@b.c is:unread"}, ""},
		"the longest search":              {node.Values{paramQuery: exactly}, ""},
		"one character too long":          {node.Values{paramQuery: exactly + "é"}, "is longer than 500 characters"},
		"missing":                         {node.Values{}, "is required"},
		"empty":                           {node.Values{paramQuery: ""}, "is required"},
		"spaces only":                     {node.Values{paramQuery: " \t "}, "is empty"},
		"a number":                        {node.Values{paramQuery: 3.0}, "is a number, must be a string"},
		"a reference":                     {node.Values{paramQuery: "from:{{ trigger.from }}"}, "is sent to Gmail as typed: a trigger has no earlier step to take a value from"},
		"the character U+0000":            {node.Values{paramQuery: "a\x00b"}, "holds the character U+0000, which cannot be stored"},
		"braces that are not a reference": {node.Values{paramQuery: "{from:a from:b}"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			errs := NewEmailReceived().Validate(tc.params)
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("refused: %v", errs)
				}
				return
			}
			if len(errs) != 1 || errs[0].Param != paramQuery || errs[0].Message != tc.want {
				t.Fatalf("errors = %v, want %s: %s", errs, paramQuery, tc.want)
			}
		})
	}
}

func TestEmailReceivedIsNeverExecuted(t *testing.T) {
	if _, err := NewEmailReceived().Execute(context.Background(), input(someSearch)); err == nil {
		t.Fatal("a trigger was executed")
	}
}

func TestWatchKeysThePollByAccountAndSearch(t *testing.T) {
	m := newMailbox(t, "Ada@Example.com")
	w := watchOf(t, m, someSearch)
	if w.Subscription != w.Resource {
		t.Errorf("subscription %q and resource %q differ: the event is unique on the subscription, which must tell searches apart", w.Subscription, w.Resource)
	}
	account, digest, ok := strings.Cut(w.Subscription, "/")
	if !ok || account != "ada@example.com" || len(digest) != 64 {
		t.Fatalf("key = %q, want <account in lowercase>/<64 hexadecimal characters>", w.Subscription)
	}
	if strings.Contains(w.Subscription, "billing") {
		t.Errorf("the key holds the search itself: %q", w.Subscription)
	}
	if m.auths[0] != "Bearer "+testToken {
		t.Errorf("the profile was asked with %q", m.auths[0])
	}
}

func TestWatchGivesOneKeyToTwoSpellingsOfASearchAndTwoToTwoSearches(t *testing.T) {
	m := newMailbox(t, "ada@example.com")
	base := watchOf(t, m, node.Values{paramQuery: "from:a  has:attachment"})
	if got := watchOf(t, m, node.Values{paramQuery: "  from:a has:attachment\t"}); got != base {
		t.Errorf("spaces changed the key: %q and %q", got.Subscription, base.Subscription)
	}
	if got := watchOf(t, m, node.Values{paramQuery: "from:b has:attachment"}); got == base {
		t.Error("two searches share a key: the second workflow would never start")
	}
	if got := watchOf(t, newMailbox(t, "bob@example.com"), node.Values{paramQuery: "from:a  has:attachment"}); got == base {
		t.Error("two accounts share a key")
	}
}

func TestWatchFailsWhenGmailFailsOrGivesNoAccount(t *testing.T) {
	var answer string
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) }))
	t.Cleanup(bad.Close)
	trigger := EmailReceived{baseURL: bad.URL}
	for name, body := range map[string]string{"no address": `{}`, "not JSON": `<html>`} {
		answer = body
		if _, err := trigger.Watch(context.Background(), input(someSearch)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	denied := input(someSearch)
	denied.Token = func(context.Context) (string, error) { return "wrong", nil }
	m := newMailbox(t, "ada@example.com")
	_, err := m.trigger().Watch(context.Background(), denied)
	var api *apiError
	if !errors.As(err, &api) || api.status != http.StatusUnauthorized {
		t.Fatalf("a refused token gave %v, want an *apiError 401", err)
	}
	if strings.Contains(err.Error(), "wrong") {
		t.Errorf("the error holds the token: %v", err)
	}
}

func TestPollSearchesTheQueryInParenthesesAfterTheCursorAndReadsEachMessage(t *testing.T) {
	m := newMailbox(t, "ada@example.com", email{
		id: "m1", from: "Bob <bob@example.com>", subject: "Invoice 42", snippet: "Please find", received: time.Date(2026, 12, 14, 9, 30, 15, 0, time.FixedZone("x", 3600)),
	})
	w := watchOf(t, m, node.Values{paramQuery: "from:a OR from:b"})
	since := time.Date(2026, 12, 14, 9, 0, 0, 500_000_000, time.UTC)
	got, err := m.trigger().Poll(context.Background(), input(node.Values{paramQuery: "from:a OR from:b"}), w, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.searches) != 1 {
		t.Fatalf("%d searches, want 1", len(m.searches))
	}
	q := m.searches[0]
	if want := "(from:a OR from:b) after:" + strconv.FormatInt(since.Unix(), 10); q.Get("q") != want {
		t.Errorf("q = %q, want %q", q.Get("q"), want)
	}
	if q.Get("maxResults") != "100" {
		t.Errorf("maxResults = %q, want 100", q.Get("maxResults"))
	}
	if r := m.reads[0]; r.Get("format") != "metadata" || strings.Join(r["metadataHeaders"], ",") != "From,Subject" {
		t.Errorf("the message was read with %v: the full format costs three times as much", r)
	}
	if !got.Complete || len(got.Occurrences) != 1 {
		t.Fatalf("result = %+v", got)
	}
	o := got.Occurrences[0]
	want := node.Values{"date": "2026-12-14T08:30:15Z", "from": "Bob <bob@example.com>", "message_id": "m1", "snippet": "Please find", "subject": "Invoice 42"}
	if o.ID != "m1" || len(o.Data) != len(want) {
		t.Fatalf("occurrence = %+v", o)
	}
	for k, v := range want {
		if o.Data[k] != v {
			t.Errorf("%s = %v, want %v", k, o.Data[k], v)
		}
	}
	for _, a := range m.auths {
		if a != "Bearer "+testToken {
			t.Errorf("a request carried %q", a)
		}
	}
}

func TestPollOfAMessageWithoutSubjectPublishesAnEmptyOne(t *testing.T) {
	m := newMailbox(t, "ada@example.com", email{id: "m1", from: "a@b.c", received: time.Now()})
	got, err := m.trigger().Poll(context.Background(), input(someSearch), watchOf(t, m, someSearch), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := got.Occurrences[0].Data["subject"]; !ok || v != "" {
		t.Errorf("subject = %#v, want an empty text: a later {{ trigger.subject }} must resolve", v)
	}
}

func TestPollOfAMailboxWithNothingNewReadsNoMessage(t *testing.T) {
	m := newMailbox(t, "ada@example.com")
	got, err := m.trigger().Poll(context.Background(), input(someSearch), watchOf(t, m, someSearch), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Complete || len(got.Occurrences) != 0 || len(m.searches) != 1 || len(m.reads) != 0 {
		t.Fatalf("result %+v after %d searches and %d reads, want a complete empty one after 1 and 0", got, len(m.searches), len(m.reads))
	}
}

func TestPollReadsEveryPageUpToItsBound(t *testing.T) {
	for _, tc := range []struct {
		name         string
		messages     int
		perPage      int // what the fake serves per page
		wantComplete bool
		wantFound    int
		wantSearches int
	}{
		{"one page", 3, 100, true, 3, 1},
		{"exactly the bound", maxPages, 1, true, maxPages, maxPages},
		{"one past the bound", maxPages + 1, 1, false, maxPages, maxPages},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMailbox(t, "ada@example.com", numbered(tc.messages)...)
			m.perPage = tc.perPage
			got, err := m.trigger().Poll(context.Background(), input(someSearch), watchOf(t, m, someSearch), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if got.Complete != tc.wantComplete || len(got.Occurrences) != tc.wantFound || len(m.searches) != tc.wantSearches {
				t.Fatalf("complete=%v found=%d searches=%d, want %v %d %d",
					got.Complete, len(got.Occurrences), len(m.searches), tc.wantComplete, tc.wantFound, tc.wantSearches)
			}
			for i, q := range m.searches[1:] {
				if q.Get("pageToken") != strconv.Itoa(i+1) {
					t.Errorf("page %d asked with the token %q", i+2, q.Get("pageToken"))
				}
			}
		})
	}
}

func TestPollGivesAMessageListedTwiceOnce(t *testing.T) {
	msgs := numbered(2)
	m := newMailbox(t, "ada@example.com", msgs[0], msgs[1], msgs[0])
	m.perPage = 1
	got, err := m.trigger().Poll(context.Background(), input(someSearch), watchOf(t, m, someSearch), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Occurrences) != 2 || len(m.reads) != 2 {
		t.Fatalf("%d occurrences and %d reads, want 2 and 2", len(got.Occurrences), len(m.reads))
	}
}

func TestPollStopsBeforeAnySearchWhenTheAccountIsNotTheRecordedOne(t *testing.T) {
	old := newMailbox(t, "ada@example.com", numbered(2)...)
	w := watchOf(t, old, someSearch)
	other := newMailbox(t, "bob@example.com", numbered(2)...)
	_, err := other.trigger().Poll(context.Background(), input(someSearch), w, time.Now())
	if !errors.Is(err, node.ErrWatchChanged) {
		t.Fatalf("error = %v, want one wrapping node.ErrWatchChanged", err)
	}
	if len(other.searches) != 0 || len(other.reads) != 0 {
		t.Errorf("%d searches and %d reads were made on the mailbox of another account", len(other.searches), len(other.reads))
	}
	// The same account with another search is no longer what was recorded either.
	if _, err := old.trigger().Poll(context.Background(), input(node.Values{paramQuery: "from:someone"}), w, time.Now()); !errors.Is(err, node.ErrWatchChanged) {
		t.Errorf("another search on the same account gave %v", err)
	}
}

func TestPollLeavesOutAMessageDeletedAfterTheSearch(t *testing.T) {
	m := newMailbox(t, "ada@example.com", numbered(3)...)
	m.gone["m2"] = true
	got, err := m.trigger().Poll(context.Background(), input(someSearch), watchOf(t, m, someSearch), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Occurrences) != 2 || got.Occurrences[0].ID != "m1" || got.Occurrences[1].ID != "m3" {
		t.Fatalf("occurrences = %+v, want m1 and m3", got.Occurrences)
	}
}

func TestPollFailsOnAnyOtherAnswerAndReturnsNothingFound(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run("search "+strconv.Itoa(status), func(t *testing.T) {
			m := newMailbox(t, "ada@example.com", numbered(2)...)
			w := watchOf(t, m, someSearch)
			m.failList = status
			got, err := m.trigger().Poll(context.Background(), input(someSearch), w, time.Now())
			var api *apiError
			if !errors.As(err, &api) || api.status != status || api.reason != "rateLimitExceeded" {
				t.Fatalf("error = %v, want an *apiError %d with the reason Gmail gave", err, status)
			}
			if len(got.Occurrences) != 0 {
				t.Errorf("a failed poll returned %d occurrences: its cursor stays, they are found again", len(got.Occurrences))
			}
		})
	}
	m := newMailbox(t, "ada@example.com", numbered(2)...)
	w := watchOf(t, m, someSearch)
	m.failGet = http.StatusServiceUnavailable
	got, err := m.trigger().Poll(context.Background(), input(someSearch), w, time.Now())
	if err == nil || len(got.Occurrences) != 0 {
		t.Fatalf("a message that cannot be read gave %+v, %v", got, err)
	}
}

func TestPollKeepsABlockedConnectionVisibleAndCallsNothing(t *testing.T) {
	m := newMailbox(t, "ada@example.com")
	in := input(someSearch)
	in.Token = func(context.Context) (string, error) { return "", fmt.Errorf("gmail: %w", connections.ErrBlocked) }
	_, err := m.trigger().Poll(context.Background(), in, node.Watch{}, time.Now())
	if !errors.Is(err, connections.ErrBlocked) {
		t.Fatalf("error = %v, want one wrapping connections.ErrBlocked", err)
	}
	if len(m.auths) != 0 {
		t.Errorf("Gmail was called %d times without a token", len(m.auths))
	}
}

func TestPollCutsAndCleansWhatAThirdPartyWrote(t *testing.T) {
	long := strings.Repeat("é", maxTextRunes+5)
	m := newMailbox(t, "ada@example.com", email{id: "m1", from: "a\x00b", subject: long, snippet: strings.Repeat("x", maxTextRunes), received: time.Now()})
	got, err := m.trigger().Poll(context.Background(), input(someSearch), watchOf(t, m, someSearch), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	data := got.Occurrences[0].Data
	if data["from"] != "a�b" {
		t.Errorf("from = %q, want U+0000 replaced: PostgreSQL refuses it", data["from"])
	}
	if subject := data["subject"].(string); subject != strings.Repeat("é", maxTextRunes) {
		t.Errorf("subject holds %d characters, want %d, cut on a character", len([]rune(subject)), maxTextRunes)
	}
	if data["snippet"] != strings.Repeat("x", maxTextRunes) {
		t.Error("a text of exactly the bound was cut")
	}
}

// A message whose answer is cut at maxAnswer (a Subject of 64 KiB and one byte
// more, which Gmail's headers can hold) cannot be decoded. It is left out with
// its id logged, and the messages around it are read: one poison message must
// not stop every poll.
func TestPollLeavesOutAMessageItsAnswerCannotBeDecodedAndLogsOnlyItsId(t *testing.T) {
	list := numbered(3)
	list[1].subject = strings.Repeat("secret subject ", maxAnswer/15+1)
	m := newMailbox(t, "ada@example.com", list...)
	var logs strings.Builder
	in := input(someSearch)
	in.Logger = slog.New(slog.NewTextHandler(&logs, nil))

	got, err := m.trigger().Poll(context.Background(), in, watchOf(t, m, someSearch), time.Now())
	if err != nil {
		t.Fatalf("poll = %v, want the poison message left out", err)
	}
	if len(got.Occurrences) != 2 || got.Occurrences[0].ID != "m1" || got.Occurrences[1].ID != "m3" || !got.Complete {
		t.Fatalf("occurrences = %+v complete = %v, want m1 and m3, complete", got.Occurrences, got.Complete)
	}
	if !strings.Contains(logs.String(), "message_id=m2") || strings.Contains(logs.String(), "secret subject") {
		t.Errorf("log = %q, want the id m2 and none of the message's text", logs.String())
	}
}
