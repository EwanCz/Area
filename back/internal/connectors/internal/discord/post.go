package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
)

const (
	paramText     = "text"
	keyMessageURL = "message_url"

	// maxText is the length of a message Discord accepts, in characters.
	maxText = 2000
	// maxAnswer bounds what is read of Discord's answer: the message it created.
	maxAnswer = 64 << 10
	// channelsURL is where a message is read, by its server, channel and id.
	channelsURL = "https://discord.com/channels"

	// maxRetries is how many times a message refused with a 429 is posted
	// again: at most maxRetries+1 posts. A 429 proves the message was not
	// posted, so waiting and posting again cannot post it twice.
	maxRetries = 3
	// maxReason bounds, in characters, the reason Discord gave for refusing a
	// message that goes into the error of the step.
	maxReason = 200
	// unknownWebhook is the code Discord gives to a webhook it does not know.
	unknownWebhook = 10015
)

// The codes of the failures of this node that clients translate, listed in the
// description of errorCode of RunStep in back/openapi.yaml. The two that break
// the connection are connections.BrokenWebhookDeleted and
// connections.BrokenWebhookRefused.
const (
	// codeRateLimited: Discord kept answering 429 for longer than the step may
	// wait, or for more than maxRetries retries. Nothing was posted.
	codeRateLimited = "discord.rate_limited"
	// codeMessageRefused: Discord refuses the message (400), or the node did
	// before asking: it is empty, or over maxText characters. Nothing was posted.
	codeMessageRefused = "discord.message_refused"
	// codeOutcomeUnknown: no complete answer (timeout, dropped connection) or
	// a 5xx. The message may or may not have been posted, and it is not posted
	// again.
	codeOutcomeUnknown = "discord.outcome_unknown"
)

var postDefinition = node.Definition{
	Type:        Service.ID + ".post_message",
	Kind:        node.KindReaction,
	Name:        "Post a message",
	Description: "Posts a message in the Discord channel you connected.",
	Params: []node.Param{
		{Name: paramText, Type: node.TypeString, Required: true, Description: "The message, 2000 characters at most."},
	},
	Keys: []string{keyMessageURL},
}

// PostMessage is the node discord.post_message: it posts a message in the
// channel the user chose when connecting Discord, through the webhook Discord
// created for it. The node takes no channel: the webhook is the channel.
//
// It never calls Input.Token. The webhook does not depend on the access token,
// which expires after 7 days: a refresh Discord refuses would break a
// connection that still posts.
//
// It posts again only after a 429, which proves the message was not posted: it
// waits what Discord asks, within what an HTTP call may last, and posts again
// at most maxRetries times. After a timeout, a dropped connection or a 5xx it
// never posts again: Discord takes no idempotency key, and those do not prove
// the message was not posted, so a retry could post it twice.
type PostMessage struct {
	baseURL string // of the Discord API; empty means defaultAPI, tests set a fake
	// sleep waits d, or returns the error of ctx if it ends first; nil waits
	// on a timer. Tests replace it, so no test waits for real.
	sleep func(ctx context.Context, d time.Duration) error
}

func (PostMessage) Definition() node.Definition { return postDefinition }

// Validate refuses a text written as is that is empty or longer than Discord
// accepts. A text holding a {{ }} reference is checked by Execute, once
// resolved: workflows.Validate checks the reference itself.
func (PostMessage) Validate(params node.Values) []node.FieldError {
	errs := node.CheckParams(postDefinition, params)
	// An empty text is already refused as missing by CheckParams.
	if s, ok := params[paramText].(string); ok && s != "" && !node.HasReference(s) {
		if err := checkText(s); err != nil {
			errs = append(errs, node.FieldError{Param: paramText, Message: err.Error()})
		}
	}
	return errs
}

// checkText refuses a message Discord would: one with nothing but spaces, and
// one over maxText characters.
func checkText(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("is empty")
	}
	if utf8.RuneCountInString(s) > maxText {
		return fmt.Errorf("is more than %d characters", maxText)
	}
	return nil
}

// message is the body of the request.
type message struct {
	Content         string          `json:"content"`
	AllowedMentions allowedMentions `json:"allowed_mentions"`
}

// allowedMentions lists what a message may ping. Parse is always the empty
// list, never null: nothing is pinged, whatever a value substituted into the
// text holds (@everyone, @here, a user, a role).
type allowedMentions struct {
	Parse []string `json:"parse"`
}

// Execute posts the message and publishes the address of its page. A value
// substituted at run time was never checked, so the text is checked again. A
// failure Discord's answer explains carries a code clients translate
// (node.Failure); no error holds the address of the webhook, which holds its
// token.
func (p PostMessage) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	text, ok := in.Params[paramText].(string)
	if !ok {
		return nil, fmt.Errorf("discord: %s is not text", paramText)
	}
	if err := checkText(text); err != nil {
		return nil, node.Fail(codeMessageRefused, fmt.Errorf("discord: %s %w", paramText, err))
	}
	if in.Webhook == nil {
		return nil, errors.New("discord: no webhook for the user")
	}
	stored, err := in.Webhook(ctx)
	if err != nil {
		return nil, fmt.Errorf("discord: %w", err)
	}
	w, err := readWebhook(stored)
	if err != nil {
		return nil, fmt.Errorf("discord: %w", err)
	}
	if w.GuildID == "" || w.ChannelID == "" { // the page of the message could not be named afterwards
		return nil, errors.New("discord: the stored webhook names no server or channel")
	}
	payload, err := json.Marshal(message{Content: text, AllowedMentions: allowedMentions{Parse: []string{}}})
	if err != nil {
		return nil, fmt.Errorf("discord: %w", err)
	}
	base := p.baseURL
	if base == "" {
		base = defaultAPI
	}
	// wait=true: without it Discord answers 204 and no message.
	address := w.address(base) + "?wait=true"
	budget := in.HTTP.Timeout // what a call to a third party may last: the one limit of the process
	if budget <= 0 {
		budget = httpclient.Defaults.Request
	}
	for waited, retries := time.Duration(0), 0; ; retries++ {
		got, err := send(ctx, in.HTTP, address, payload)
		if err != nil {
			return nil, err
		}
		switch {
		case got.status == http.StatusOK:
			return published(got.body, w)
		case got.status != http.StatusTooManyRequests:
			return nil, refusal(got, w)
		}
		// A 429 proves the message was not posted: it may be posted again.
		wait, err := got.rateLimit(retries, budget-waited)
		if err != nil {
			return nil, node.Fail(codeRateLimited, err)
		}
		if err := p.pause(ctx, wait); err != nil {
			return nil, fmt.Errorf("discord: waiting to post again: %w", err)
		}
		waited += wait
	}
}

// published reads the id of the message Discord created, from its answer to a
// post, and returns the keys the node publishes.
func published(body []byte, w webhook) (node.Values, error) {
	var posted struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &posted); err != nil || posted.ID == "" {
		return nil, errors.New("discord answered 200 without the id of the message")
	}
	return node.Values{keyMessageURL: strings.Join([]string{channelsURL, url.PathEscape(w.GuildID), url.PathEscape(w.ChannelID), url.PathEscape(posted.ID)}, "/")}, nil
}

// answer is what Discord answered to one post: its status, the header
// Retry-After and the body, at most maxAnswer bytes of it.
type answer struct {
	status     int
	retryAfter string
	body       []byte
}

// send posts payload once and reads the answer. An error is the failure of the
// step, free of the address, which holds the token of the webhook: Discord did
// not answer completely, so the message may have been posted.
func send(ctx context.Context, client *http.Client, address string, payload []byte) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(payload))
	if err != nil {
		return answer{}, errors.New("discord: the request cannot be built") // an error of NewRequest holds the address
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return answer{}, unknownOutcome(ctx, fmt.Errorf("discord: %w", httpclient.Explain(ctx, client, httpclient.WithoutAddress(err))))
	}
	defer func() { _ = res.Body.Close() }()
	body, err := httpclient.ReadAnswer(ctx, client, res, maxAnswer)
	got := answer{status: res.StatusCode, retryAfter: res.Header.Get("Retry-After"), body: body}
	// The body of a 429 only tells how long to wait, which its header says too.
	if err != nil && res.StatusCode != http.StatusTooManyRequests {
		return answer{}, unknownOutcome(ctx, fmt.Errorf("discord: reading its answer: %w", httpclient.WithoutAddress(err)))
	}
	return got, nil
}

// unknownOutcome returns err as the failure codeOutcomeUnknown, unless the
// context ended: the worker stopping or the job timing out cut the call, which
// does not tell what Discord did either, but is not Discord's.
func unknownOutcome(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	return node.Fail(codeOutcomeUnknown, err)
}

// rateLimit says how long to wait before posting again after this 429, which
// was the retries-th, when the step may still wait left. The error says why it
// may not, and holds no part of the webhook.
func (a answer) rateLimit(retries int, left time.Duration) (time.Duration, error) {
	seconds, ok := a.retryAfterSeconds()
	switch {
	case retries >= maxRetries:
		return 0, fmt.Errorf("discord: still rate limited after %d retries", maxRetries)
	case !ok:
		return 0, errors.New("discord: rate limited, and it does not say for how long")
	case seconds > left.Seconds():
		return 0, fmt.Errorf("discord: rate limited, it asks to wait %gs and the step may wait %gs more", seconds, left.Seconds())
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

// retryAfterSeconds reads how long Discord asks to wait, in seconds: the field
// retry_after of the body, which has the fraction, else the header Retry-After.
// Both are written by a third party: only a finite number of 0 or more counts.
func (a answer) retryAfterSeconds() (float64, bool) {
	var body struct {
		RetryAfter *float64 `json:"retry_after"`
	}
	if json.Unmarshal(a.body, &body) == nil && body.RetryAfter != nil && validWait(*body.RetryAfter) {
		return *body.RetryAfter, true
	}
	if header, err := strconv.ParseFloat(strings.TrimSpace(a.retryAfter), 64); err == nil && validWait(header) {
		return header, true
	}
	return 0, false
}

func validWait(seconds float64) bool { return seconds >= 0 && !math.IsInf(seconds, 0) } // NaN is no 0 or more

// pause waits d, or until ctx ends.
func (p PostMessage) pause(ctx context.Context, d time.Duration) error {
	if p.sleep != nil {
		return p.sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// refusal is the failure for an answer that is neither a message nor a 429.
// Discord's own words go in the text only when they are the reason the user
// can act on (a refused message); the token of the webhook never does.
func refusal(a answer, w webhook) error {
	var body struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Errors  struct {
			Content struct {
				Errors []struct {
					Message string `json:"message"`
				} `json:"_errors"`
			} `json:"content"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(a.body, &body) // an answer that is no JSON has no code and no message
	switch {
	case a.status == http.StatusNotFound && body.Code == unknownWebhook:
		return node.Fail(connections.BrokenWebhookDeleted, errors.New("discord: the webhook was deleted in the channel (answered 404, unknown webhook)"))
	case a.status == http.StatusUnauthorized:
		return node.Fail(connections.BrokenWebhookRefused, errors.New("discord: the token of the webhook is refused (answered 401)"))
	case a.status == http.StatusBadRequest:
		reason := body.Message
		if len(body.Errors.Content.Errors) > 0 { // the field that is wrong, as "Invalid Form Body" does not say which
			reason += ": " + body.Errors.Content.Errors[0].Message
		}
		return node.Fail(codeMessageRefused, fmt.Errorf("discord: the message is refused: %s", readable(reason, w)))
	case a.status >= 500 && a.status < 600:
		return node.Fail(codeOutcomeUnknown, fmt.Errorf("discord answered %d", a.status))
	}
	return fmt.Errorf("discord answered %d", a.status)
}

// readable is reason, written by Discord, as it goes into an error: bounded to
// maxReason characters, and a sentence in its place when Discord gave none or
// when it repeats the webhook, whose address holds a token.
func readable(reason string, w webhook) string {
	reason = strings.TrimSpace(reason)
	switch {
	case reason == "":
		return "Discord gave no reason"
	case strings.Contains(reason, w.Token) || strings.Contains(reason, "/webhooks/"):
		return "Discord gave no reason that can be shown"
	}
	if runes := []rune(reason); len(runes) > maxReason {
		return string(runes[:maxReason]) + "…"
	}
	return reason
}
