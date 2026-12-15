package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/node"
)

const (
	paramTitle     = "title"
	paramBody      = "body"
	keyIssueURL    = "url"
	keyIssueNumber = "number"

	// maxTitle and maxBody are the lengths of an issue's title and body that
	// GitHub accepts, in characters. GitHub's REST documentation states neither:
	// they are those of its validation messages ("Title is too long (maximum is
	// 256 characters)", "Body is too long (maximum is 65536 characters)"), not
	// tried against the real API.
	maxTitle = 256
	maxBody  = 65536
)

var createIssueDefinition = node.Definition{
	Type:        Service.ID + ".create_issue",
	Kind:        node.KindReaction,
	Name:        "Create an issue",
	Description: "Opens an issue in a repository, as you.",
	Params: []node.Param{
		repositoryParam,
		{Name: paramTitle, Type: node.TypeString, Required: true, Description: "The title, 256 characters at most."},
		{Name: paramBody, Type: node.TypeString, Description: "The description, in Markdown, 65536 characters at most. Optional."},
	},
	Keys: []string{keyIssueNumber, keyIssueURL},
}

// CreateIssue is the node github.create_issue: it opens an issue in a
// repository as the user, through GitHub's endpoint for creating an issue.
//
// It never retries, and GitHub takes no idempotency key: a run executed twice
// opens the issue twice.
type CreateIssue struct {
	baseURL string // of the GitHub API; empty means defaultAPI, tests set a fake
}

func (CreateIssue) Definition() node.Definition { return createIssueDefinition }

// Validate refuses a literal repository that is not owner/name, a literal title
// that holds only spaces or is too long, and a literal body that is too long. A
// value holding a {{ }} reference is checked by Execute, once resolved.
func (CreateIssue) Validate(params node.Values) []node.FieldError {
	return validateParams(createIssueDefinition, params, createIssueChecks)
}

// createIssueChecks are the checks of Execute, by parameter, for Validate.
var createIssueChecks = []paramCheck{
	{paramRepository, func(v any) error { _, err := repository(v); return err }},
	{paramTitle, func(v any) error { _, err := issueTitle(v); return err }},
	{paramBody, func(v any) error { _, err := issueBody(v); return err }},
}

// Execute opens the issue and publishes its address and number. A value
// substituted at run time was never checked, so every parameter is checked
// again here, before GitHub is called.
func (c CreateIssue) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	repo, err := repository(in.Params[paramRepository])
	if err != nil {
		return nil, fmt.Errorf("github: %s %w", paramRepository, err)
	}
	title, err := issueTitle(in.Params[paramTitle])
	if err != nil {
		return nil, fmt.Errorf("github: %s %w", paramTitle, err)
	}
	body, err := issueBody(in.Params[paramBody])
	if err != nil {
		return nil, fmt.Errorf("github: %s %w", paramBody, err)
	}
	sent := struct {
		Title string `json:"title"`
		Body  string `json:"body,omitempty"`
	}{title, body}
	var created struct {
		HTMLURL string `json:"html_url"`
		Number  int    `json:"number"`
	}
	if err := post(ctx, in, c.baseURL, "/repos/"+repo+"/issues", sent, &created); err != nil {
		return nil, fmt.Errorf("github: creating an issue in %s: %w", repo, err)
	}
	if created.HTMLURL == "" || created.Number <= 0 {
		return nil, fmt.Errorf("github: creating an issue in %s: github answered %d without the address or the number of the issue", repo, http.StatusCreated)
	}
	return node.Values{keyIssueURL: created.HTMLURL, keyIssueNumber: float64(created.Number)}, nil
}

// issueTitle reads the title: text holding more than spaces, 256 characters at
// most, which GitHub would refuse with 422.
func issueTitle(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", errors.New("is not text")
	}
	if strings.TrimSpace(s) == "" {
		return "", errors.New("is empty")
	}
	if utf8.RuneCountInString(s) > maxTitle {
		return "", fmt.Errorf("is more than %d characters", maxTitle)
	}
	return s, nil
}

// issueBody reads the body: text of 65536 characters at most, or nothing, since
// GitHub takes an issue without one.
func issueBody(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", errors.New("is not text")
	}
	if utf8.RuneCountInString(s) > maxBody {
		return "", fmt.Errorf("is more than %d characters", maxBody)
	}
	return s, nil
}
