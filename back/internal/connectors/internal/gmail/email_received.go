package gmail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/node"
)

const (
	// EmailReceivedType is the type of the trigger that waits for an email.
	EmailReceivedType = "gmail.email_received"

	paramQuery = "query"

	// maxQueryRunes bounds the search a user types: it is stored with the
	// workflow and sent to Gmail at every poll. Provisional.
	maxQueryRunes = 500
	// pageSize is how many message ids a poll asks for per page: Gmail's largest.
	pageSize = 100
	// maxPages bounds the pages a poll reads, so one poll costs a bounded number
	// of calls whatever the mailbox holds. Provisional (ADR 0011).
	maxPages = 10
	// maxTextRunes bounds each text a poll publishes: the sender and the
	// subject are chosen by a third party and stored in the event.
	maxTextRunes = 1000

	defaultBaseURL = "https://gmail.googleapis.com/gmail/v1/users/me"
)

var emailReceivedDefinition = node.Definition{
	Type:        EmailReceivedType,
	Kind:        node.KindAction,
	Name:        "A new email matches a search",
	Description: "Starts when a new email that matches a Gmail search arrives in your mailbox.",
	Params: []node.Param{
		{Name: paramQuery, Type: node.TypeString, Required: true, Description: "A Gmail search, as typed in the Gmail search box: from:billing has:attachment."},
	},
	Keys:      []string{"date", "from", keyMessageID, "snippet", "subject"},
	Detection: node.DetectionPolling,
}

// EmailReceived is the trigger gmail.email_received. It is found by polling:
// Poll asks Gmail for the messages that match the search of the workflow and
// came after a date, then reads the sender, the subject and the snippet of each.
//
// What an enabled workflow watches is the user's Gmail account together with
// the search (Watch), because a message may match two searches of one user and
// each workflow must be started by it: the event is stored once per key and
// message id, so the key must tell the searches apart.
type EmailReceived struct {
	baseURL string // of the Gmail API of the user "me"; tests replace it
}

// NewEmailReceived returns the trigger that calls Gmail's API.
func NewEmailReceived() EmailReceived { return EmailReceived{baseURL: defaultBaseURL} }

func (EmailReceived) Definition() node.Definition { return emailReceivedDefinition }

// Validate refuses a search that is empty once its spaces are removed, longer
// than maxQueryRunes, or holding a {{ }} reference or the character U+0000. A
// trigger has no earlier step to read a value from, and the search is sent to
// Gmail as typed. It makes no call: whether Gmail understands the search is
// not known before the first poll, and Gmail answers a search it does not
// understand with no message.
func (EmailReceived) Validate(params node.Values) []node.FieldError {
	errs := node.CheckParams(emailReceivedDefinition, params)
	query, ok := params[paramQuery].(string)
	if !ok || node.Missing(params, paramQuery) {
		return errs // CheckParams said why
	}
	switch {
	case strings.TrimSpace(query) == "":
		errs = append(errs, node.FieldError{Param: paramQuery, Message: "is empty"})
	case utf8.RuneCountInString(query) > maxQueryRunes:
		errs = append(errs, node.FieldError{Param: paramQuery, Message: fmt.Sprintf("is longer than %d characters", maxQueryRunes)})
	case node.HasReference(query):
		errs = append(errs, node.FieldError{Param: paramQuery, Message: "is sent to Gmail as typed: a trigger has no earlier step to take a value from"})
	case node.HasNUL(query):
		errs = append(errs, node.FieldError{Param: paramQuery, Message: "holds the character U+0000, which cannot be stored"})
	}
	return errs
}

// Execute fails: the engine takes a trigger's keys from its event and never
// executes a trigger.
func (EmailReceived) Execute(context.Context, node.Input) (node.Values, error) {
	return nil, errors.New("a trigger is not executed")
}

// Watch returns the key of the poll of this search on the account the token
// belongs to, as both the subscription and the resource: see the type. The
// account is the address Gmail gives for the token, in lowercase; the search
// is reduced to its words, so two spellings that differ only by spaces share
// one poll. The key holds a digest of the search, never the search itself.
func (t EmailReceived) Watch(ctx context.Context, in node.Input) (node.Watch, error) {
	account, err := t.account(ctx, in)
	if err != nil {
		return node.Watch{}, err
	}
	query, _ := in.Params[paramQuery].(string)
	key := pollKey(account, query)
	return node.Watch{Subscription: key, Resource: key}, nil
}

// pollKey is "<account>/<sha-256 of the normalised search, in hexadecimal>":
// at most 254 characters of address (RFC 5321), a slash and 64 of digest.
func pollKey(account, query string) string {
	sum := sha256.Sum256([]byte(strings.Join(strings.Fields(query), " ")))
	return strings.ToLower(account) + "/" + hex.EncodeToString(sum[:])
}

// account asks Gmail for the address the token belongs to.
func (t EmailReceived) account(ctx context.Context, in node.Input) (string, error) {
	var profile struct {
		EmailAddress string `json:"emailAddress"`
	}
	if err := t.get(ctx, in, "/profile", nil, &profile); err != nil {
		return "", err
	}
	if profile.EmailAddress == "" {
		return "", errors.New("gmail answered 200 without the address of the account")
	}
	return profile.EmailAddress, nil
}

// Poll finds the messages that match the search and came after since, in at
// most maxPages pages of pageSize, then reads the sender, the subject, the
// snippet and the date Gmail received each at. The search is sent in
// parentheses, so an OR in it cannot take the date with it: `(<search>)
// after:<seconds>`.
//
// It first checks that the token still belongs to the account w records,
// before any search: otherwise the user's workflow would start on the mailbox
// of another account. The error then wraps node.ErrWatchChanged.
//
// A message deleted between the search and its reading is left out, and so is
// one whose answer cannot be decoded (cut at maxAnswer, for instance, by a huge
// header): it would otherwise stop every poll for good. Any other
// answer of Gmail is returned as an error and nothing found is returned with
// it: the caller keeps its cursor, so the next poll finds it again.
func (t EmailReceived) Poll(ctx context.Context, in node.Input, w node.Watch, since time.Time) (node.PollResult, error) {
	account, err := t.account(ctx, in)
	if err != nil {
		return node.PollResult{}, err
	}
	query, _ := in.Params[paramQuery].(string)
	if pollKey(account, query) != w.Subscription {
		return node.PollResult{}, fmt.Errorf("gmail: %w", node.ErrWatchChanged)
	}
	ids, complete, err := t.search(ctx, in, "("+query+") after:"+strconv.FormatInt(since.Unix(), 10))
	if err != nil {
		return node.PollResult{}, err
	}
	found := make([]node.Occurrence, 0, len(ids))
	for _, id := range ids {
		data, err := t.read(ctx, in, id)
		var gone *apiError
		if errors.As(err, &gone) && gone.status == http.StatusNotFound {
			continue
		}
		if errors.Is(err, errUnreadable) {
			// One message that cannot be read must not stop every later one: the
			// cursor would never move. Only its id is logged, the rest is a
			// third party's text.
			in.Logger.Warn("gmail: message left out, its answer cannot be read", "message_id", id)
			continue
		}
		if err != nil {
			return node.PollResult{}, err
		}
		found = append(found, node.Occurrence{ID: id, Data: data})
	}
	return node.PollResult{Occurrences: found, Complete: complete}, nil
}

// search lists the ids of the messages that match q, each once, and reports
// whether it read them all: false when maxPages pages were read and Gmail
// offers another.
func (t EmailReceived) search(ctx context.Context, in node.Input, q string) (ids []string, complete bool, err error) {
	seen := map[string]bool{}
	next := ""
	for range maxPages {
		query := url.Values{"q": {q}, "maxResults": {strconv.Itoa(pageSize)}}
		if next != "" {
			query.Set("pageToken", next)
		}
		var page struct {
			Messages []struct {
				ID string `json:"id"`
			} `json:"messages"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := t.get(ctx, in, "/messages", query, &page); err != nil {
			return nil, false, err
		}
		for _, m := range page.Messages {
			if m.ID != "" && !seen[m.ID] {
				seen[m.ID] = true
				ids = append(ids, m.ID)
			}
		}
		if next = page.NextPageToken; next == "" {
			return ids, true, nil
		}
	}
	return ids, false, nil
}

// read gets the sender, the subject, the snippet and the date of message id,
// in the metadata format: the full one costs three times as many quota units.
// The date is the one Gmail received the message at, in UTC, which the sender
// does not choose. Texts are cut at maxTextRunes and cleaned of U+0000, which
// PostgreSQL refuses to store.
func (t EmailReceived) read(ctx context.Context, in node.Input, id string) (node.Values, error) {
	var m struct {
		ID           string `json:"id"`
		Snippet      string `json:"snippet"`
		InternalDate string `json:"internalDate"`
		Payload      struct {
			Headers []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"headers"`
		} `json:"payload"`
	}
	query := url.Values{"format": {"metadata"}, "metadataHeaders": {"From", "Subject"}}
	if err := t.get(ctx, in, "/messages/"+url.PathEscape(id), query, &m); err != nil {
		return nil, err
	}
	header := func(name string) string {
		for _, h := range m.Payload.Headers {
			if strings.EqualFold(h.Name, name) {
				return h.Value
			}
		}
		return ""
	}
	date := ""
	if ms, err := strconv.ParseInt(m.InternalDate, 10, 64); err == nil {
		date = time.UnixMilli(ms).UTC().Format(time.RFC3339)
	}
	return node.Values{
		"date":       date,
		"from":       text(header("From")),
		keyMessageID: id,
		"snippet":    text(m.Snippet),
		"subject":    text(header("Subject")),
	}, nil
}

// text cuts s at maxTextRunes characters and replaces U+0000.
func text(s string) string {
	if utf8.RuneCountInString(s) > maxTextRunes {
		s = string([]rune(s)[:maxTextRunes])
	}
	return node.WithoutNUL(s).(string)
}

// get calls path of the user's Gmail API with the user's token and decodes the
// answer into out.
func (t EmailReceived) get(ctx context.Context, in node.Input, path string, query url.Values, out any) error {
	token, err := accessToken(ctx, in)
	if err != nil {
		return err
	}
	target := t.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("gmail: %w", err)
	}
	answer, err := call(ctx, in.HTTP, token, req)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("gmail: reading its answer: %w: %w", errUnreadable, err)
	}
	return nil
}
