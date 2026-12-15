package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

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
// It never retries, and Discord takes no idempotency key: a timeout does not
// prove the message was not posted, so a retry could post it twice.
type PostMessage struct {
	baseURL string // of the Discord API; empty means defaultAPI, tests set a fake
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
// substituted at run time was never checked, so the text is checked again. No
// error holds the address of the webhook, which holds its token.
func (p PostMessage) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	text, ok := in.Params[paramText].(string)
	if !ok {
		return nil, fmt.Errorf("discord: %s is not text", paramText)
	}
	if err := checkText(text); err != nil {
		return nil, fmt.Errorf("discord: %s %w", paramText, err)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.address(base)+"?wait=true", bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("discord: the request cannot be built") // an error of NewRequest holds the address
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := in.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("discord: %w", httpclient.Explain(ctx, in.HTTP, httpclient.WithoutAddress(err)))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discord answered %d", res.StatusCode)
	}
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return nil, fmt.Errorf("discord: reading its answer: %w", httpclient.Explain(ctx, in.HTTP, httpclient.WithoutAddress(err)))
	}
	var posted struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(answer, &posted); err != nil || posted.ID == "" {
		return nil, errors.New("discord answered 200 without the id of the message")
	}
	return node.Values{keyMessageURL: strings.Join([]string{channelsURL, url.PathEscape(w.GuildID), url.PathEscape(w.ChannelID), url.PathEscape(posted.ID)}, "/")}, nil
}
