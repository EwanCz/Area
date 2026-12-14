package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/EwanCz/Area/back/internal/node"
)

const (
	// defaultAPI is GitHub's REST API; a node with no base URL of its own
	// calls it.
	defaultAPI = "https://api.github.com"
	// apiVersion is the version of the REST API every call asks for, the one
	// the nodes were written and tested against.
	apiVersion = "2022-11-28"
	// maxAnswer bounds what is read of GitHub's answer to a post.
	maxAnswer = 64 << 10
	// maxPage bounds what is read of one page of a listing: GitHub describes
	// each of up to 100 repositories with some 80 members, several KiB each.
	maxPage = 4 << 20
)

// callTimeout bounds one call, whatever client the engine hands the node.
// Tests shorten it.
var callTimeout = 10 * time.Second

// APIError is an answer of the GitHub API other than the one a node expects.
// Its text never holds the token.
type APIError struct {
	Status  int
	Message string // GitHub's "message"
	// RateLimited is set on a 429, and on a 403 that carries Retry-After or
	// X-RateLimit-Remaining: 0: waiting may help, the request is not wrong.
	RateLimited bool
}

func (e *APIError) Error() string {
	text := fmt.Sprintf("github answered %d", e.Status)
	if e.Message != "" {
		text += " (" + e.Message + ")"
	}
	if cause := e.cause(); cause != "" {
		text += ": " + cause
	}
	return text
}

// cause says what the status usually means for a user of AREA. A 403 is never
// read as a bad token: it is a missing permission or a locked conversation far
// more often.
func (e *APIError) cause() string {
	switch {
	case e.RateLimited:
		return "rate limit reached, try again later"
	case e.Status == http.StatusUnauthorized:
		return "the token of the user was refused: reconnect GitHub"
	case e.Status == http.StatusForbidden:
		return "the GitHub App lacks a permission on the repository, or the conversation is locked"
	case e.Status == http.StatusNotFound:
		return "not found, or the GitHub App is not installed on the repository"
	}
	return ""
}

// post sends body, encoded as JSON, to path of the GitHub API at baseURL
// (defaultAPI when empty) as the user of in. On 201 Created it decodes the
// answer into out; on any other status it returns an *APIError. It never
// retries.
func post(ctx context.Context, in node.Input, baseURL, path string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return call(ctx, in, http.MethodPost, baseURL, path, payload, http.StatusCreated, maxAnswer, out)
}

// get reads path of the GitHub API at baseURL (defaultAPI when empty) as the
// user of in. On 200 OK it decodes the answer, read up to maxPage bytes, into
// out; on any other status it returns an *APIError. It never retries.
func get(ctx context.Context, in node.Input, baseURL, path string, out any) error {
	return call(ctx, in, http.MethodGet, baseURL, path, nil, http.StatusOK, maxPage, out)
}

// call sends payload (none when nil) with method to path of the GitHub API at
// baseURL as the user of in, and decodes into out an answer of status want, of
// which it reads limit bytes at most.
func call(ctx context.Context, in node.Input, method, baseURL, path string, payload []byte, want int, limit int64, out any) error {
	if in.Token == nil {
		return errors.New("no access token for the user")
	}
	token, err := in.Token(ctx)
	if err != nil {
		return err
	}
	if baseURL == "" {
		baseURL = defaultAPI
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token) // never in the URL: a *url.Error holds it
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := in.HTTP
	if client == nil {
		client = http.DefaultClient // bounded by callTimeout all the same
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return fmt.Errorf("reading the answer of github: %w", err)
	}
	if res.StatusCode != want {
		return apiError(res, answer)
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("github answered %d with a body that is not the expected JSON: %w", res.StatusCode, err)
	}
	return nil
}

// apiError reads GitHub's error answer.
func apiError(res *http.Response, answer []byte) *APIError {
	var body struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(answer, &body) // an answer without a message keeps an empty one
	limited := res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusForbidden &&
		(res.Header.Get("Retry-After") != "" || res.Header.Get("X-RateLimit-Remaining") == "0")
	return &APIError{Status: res.StatusCode, Message: body.Message, RateLimited: limited}
}
