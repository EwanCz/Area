package github

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
)

const (
	paramNumber   = "number"
	paramText     = "text"
	keyCommentURL = "comment_url"
)

var commentDefinition = node.Definition{
	Type:        Service.ID + ".comment_pull_request",
	Kind:        node.KindReaction,
	Name:        "Comment on a pull request",
	Description: "Posts a comment on a pull request, as you.",
	Params: []node.Param{
		{Name: paramRepository, Type: node.TypeString, Required: true, Description: "The repository, as owner/name."},
		{Name: paramNumber, Type: node.TypeNumber, Required: true, Description: "The number of the pull request."},
		{Name: paramText, Type: node.TypeString, Required: true, Description: "The comment, in Markdown."},
	},
	Keys: []string{keyCommentURL},
}

// CommentPullRequest is the node github.comment_pull_request: it posts a
// comment on a pull request as the user, through GitHub's endpoint for issue
// comments, since every pull request is an issue. That endpoint takes an issue
// number too, and the node does not tell them apart.
//
// It never retries, and GitHub takes no idempotency key: a run executed twice
// posts the comment twice.
type CommentPullRequest struct {
	baseURL string // of the GitHub API; empty means defaultAPI, tests set a fake
}

func (CommentPullRequest) Definition() node.Definition { return commentDefinition }

// Validate refuses a literal repository that is not owner/name, a literal
// number that is not a pull request number, and a text that is not text or
// holds only spaces. A value holding a {{ }} reference is checked by Execute,
// once resolved; workflows.Validate checks the reference itself.
func (CommentPullRequest) Validate(params node.Values) []node.FieldError {
	errs := node.CheckParams(commentDefinition, params)
	for _, c := range commentChecks {
		v := params[c.param]
		if node.Missing(params, c.param) || holdsReference(v) {
			continue // CheckParams reports a missing required one
		}
		if err := c.check(v); err != nil {
			errs = append(errs, node.FieldError{Param: c.param, Message: err.Error()})
		}
	}
	return errs
}

// commentChecks are the checks of Execute, by parameter, for Validate.
var commentChecks = []struct {
	param string
	check func(any) error
}{
	{paramRepository, func(v any) error { _, err := repository(v); return err }},
	{paramNumber, func(v any) error { _, err := pullNumber(v); return err }},
	{paramText, func(v any) error { _, err := text(v); return err }},
}

// holdsReference reports whether v is a text holding a {{ }} reference, whose
// value is known only when the run starts.
func holdsReference(v any) bool {
	s, ok := v.(string)
	return ok && strings.Contains(s, "{{")
}

// Execute posts the comment and publishes the address of its page. A value
// substituted at run time was never checked, so every parameter is checked
// again here.
func (c CommentPullRequest) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	repo, err := repository(in.Params[paramRepository])
	if err != nil {
		return nil, fmt.Errorf("github: %s %w", paramRepository, err)
	}
	number, err := pullNumber(in.Params[paramNumber])
	if err != nil {
		return nil, fmt.Errorf("github: %s %w", paramNumber, err)
	}
	body, err := text(in.Params[paramText])
	if err != nil {
		return nil, fmt.Errorf("github: %s %w", paramText, err)
	}
	var created struct {
		HTMLURL string `json:"html_url"`
	}
	path := fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number)
	sent := struct {
		Body string `json:"body"`
	}{body}
	if err := post(ctx, in, c.baseURL, path, sent, &created); err != nil {
		return nil, fmt.Errorf("github: commenting on %s#%d: %w", repo, number, err)
	}
	if created.HTMLURL == "" {
		return nil, fmt.Errorf("github: commenting on %s#%d: github answered %d without the address of the comment", repo, number, http.StatusCreated)
	}
	return node.Values{keyCommentURL: created.HTMLURL}, nil
}

// repository reads owner/name.
func repository(v any) (string, error) {
	s, _ := v.(string)
	if !validRepository(s) {
		return "", errors.New("is not owner/name")
	}
	return s, nil
}

// pullNumber reads the number of a pull request: a whole number from 1 to
// math.MaxInt32, given as a JSON number or as decimal text, since a reference
// that fills the whole value may reach the node as either.
func pullNumber(v any) (int, error) {
	var f float64
	switch v := v.(type) {
	case float64:
		f = v
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0, errors.New("is not a whole number")
		}
		f = float64(n)
	default:
		return 0, errors.New("is not a whole number")
	}
	if f != math.Trunc(f) {
		return 0, errors.New("is not a whole number")
	}
	if f < 1 || f > math.MaxInt32 {
		return 0, fmt.Errorf("is not from 1 to %d", math.MaxInt32)
	}
	return int(f), nil
}

// text reads the comment: text holding more than spaces, which GitHub would
// refuse with 422.
func text(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", errors.New("is not text")
	}
	if strings.TrimSpace(s) == "" {
		return "", errors.New("is empty")
	}
	return s, nil
}
