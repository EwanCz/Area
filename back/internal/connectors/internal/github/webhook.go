// Package github reads the webhooks of a GitHub App.
package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// signaturePrefix precedes the hexadecimal HMAC in X-Hub-Signature-256.
const signaturePrefix = "sha256="

// Receiver reads the webhooks signed with the secret of the GitHub App.
type Receiver struct{ secret []byte }

// NewReceiver returns a Receiver for secret, which must not be empty: anyone
// can sign with an empty key.
func NewReceiver(secret string) *Receiver { return &Receiver{secret: []byte(secret)} }

// receiver is how the product reads the webhooks of GitHub, given their secret.
func receiver(secret string) webhook.Receiver { return NewReceiver(secret) }

// Verify checks X-Hub-Signature-256, the HMAC-SHA256 of body.
func (r *Receiver) Verify(header http.Header, body []byte) error {
	signature, ok := strings.CutPrefix(header.Get("X-Hub-Signature-256"), signaturePrefix)
	if !ok {
		return errors.New("X-Hub-Signature-256 is missing or is not a sha256 signature")
	}
	got, err := hex.DecodeString(signature)
	if err != nil {
		return errors.New("X-Hub-Signature-256 is not hexadecimal")
	}
	mac := hmac.New(sha256.New, r.secret)
	mac.Write(body)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return errors.New("the signature does not match the body")
	}
	return nil
}

// eventSource is where an event comes from, in the payload of every event the
// product reads: the installation of the App, and the repository.
type eventSource struct {
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
}

// pullRequestEvent holds the members of a pull_request payload the product reads.
type pullRequestEvent struct {
	Action string `json:"action"`
	Number int    `json:"number"`
	eventSource
	PullRequest struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		Draft   bool   `json:"draft"`
		User    struct {
			Login string `json:"login"`
		} `json:"user"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	} `json:"pull_request"`
}

// Parse turns an opened pull request or an opened issue into a delivery and
// ignores every other event. X-GitHub-Event and X-GitHub-Delivery are not
// covered by the signature, so the body must hold what the event announces, and
// the id of the occurrence is read from it: pull_request.id and issue.id are
// the same in a redelivery, and cannot be changed by someone replaying a signed
// body.
func (r *Receiver) Parse(header http.Header, body []byte) (webhook.Delivery, error) {
	// Checked for every event, so that a webhook set to
	// application/x-www-form-urlencoded fails on its first ping.
	if !json.Valid(body) {
		return webhook.Delivery{}, errors.New("the body is not JSON: set the content type of the webhook to application/json")
	}
	switch header.Get("X-GitHub-Event") {
	case "":
		return webhook.Delivery{}, errors.New("X-GitHub-Event is missing")
	case "pull_request":
		return parsePullRequest(body)
	case "issues":
		return parseIssue(body)
	default:
		return webhook.Delivery{}, webhook.ErrIgnored
	}
}

// parsePullRequest reads the body of a pull_request event.
func parsePullRequest(body []byte) (webhook.Delivery, error) {
	var e pullRequestEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return webhook.Delivery{}, fmt.Errorf("reading the pull_request payload: %w", err)
	}
	if e.Action != "opened" {
		return webhook.Delivery{}, webhook.ErrIgnored
	}
	pr := e.PullRequest
	if pr.ID <= 0 || e.Installation.ID <= 0 || e.Number <= 0 || e.Repository.ID <= 0 || e.Repository.FullName == "" || pr.User.Login == "" || pr.Base.Ref == "" || pr.HTMLURL == "" {
		return webhook.Delivery{}, errors.New("the pull_request payload lacks pull_request.id, installation.id, number, repository.id, repository.full_name, pull_request.user.login, pull_request.base.ref or pull_request.html_url")
	}
	return webhook.Delivery{
		Subscription: strconv.FormatInt(e.Installation.ID, 10),
		Resource:     strconv.FormatInt(e.Repository.ID, 10), // what Watch records: a renamed repository keeps it
		ID:           strconv.FormatInt(pr.ID, 10),
		Type:         PullRequestOpenedType,
		Data: node.Values{
			"repository":  e.Repository.FullName,
			"number":      float64(e.Number),
			"title":       pr.Title,
			"author":      pr.User.Login,
			"base_branch": pr.Base.Ref,
			"url":         pr.HTMLURL,
			"draft":       pr.Draft,
		},
	}, nil
}
