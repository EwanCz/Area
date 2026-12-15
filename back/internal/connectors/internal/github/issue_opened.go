package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// IssueOpenedType is the type parseIssue gives an opened issue, and the
// trigger that waits for it.
const IssueOpenedType = "github.issue_opened"

// issueIDPrefix starts the id of the occurrence of an opened issue. An event is
// identified by its installation and this id only, whatever its type, and the
// ids GitHub gives to issues and to pull requests are not drawn from one
// sequence: a pull request and an issue may share a number, and the second
// would be dropped as a duplicate of the first.
const issueIDPrefix = "issue:"

// labelSeparator joins the names of the labels of an issue in the key `labels`.
const labelSeparator = ", "

var issueOpenedDefinition = node.Definition{
	Type:        IssueOpenedType,
	Kind:        node.KindAction,
	Name:        "An issue is opened",
	Description: "Starts when an issue is opened in the repository. A pull request is not an issue.",
	Params:      []node.Param{repositoryParam},
	Keys:        []string{"author", "labels", "number", "repository", "title", "url"},
	Detection:   node.DetectionWebhook,
}

// IssueOpened is the trigger github.issue_opened. parseIssue turns the webhook
// into its event; the trigger declares it, and Watch finds the repository an
// enabled workflow watches, as the trigger of an opened pull request does.
type IssueOpened struct {
	baseURL string // of the GitHub API; empty means defaultAPI, tests set a fake
}

func (IssueOpened) Definition() node.Definition { return issueOpenedDefinition }

func (IssueOpened) Validate(params node.Values) []node.FieldError {
	return validateRepositoryTrigger(issueOpenedDefinition, params)
}

// Execute fails: the engine takes a trigger's keys from its event and never
// executes a trigger.
func (IssueOpened) Execute(context.Context, node.Input) (node.Values, error) {
	return nil, errTriggerNotExecuted
}

// Watch and Recheck check the repository the trigger names, see watchRepository
// and recheckRepository.
func (t IssueOpened) Watch(ctx context.Context, in node.Input) (node.Watch, error) {
	return watchRepository(ctx, in, t.baseURL)
}

func (t IssueOpened) Recheck(ctx context.Context, in node.Input, w node.Watch) error {
	return recheckRepository(ctx, in, t.baseURL, w)
}

// issueEvent holds the members of an issues payload the product reads.
type issueEvent struct {
	Action       string `json:"action"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
	Issue struct {
		ID      int64  `json:"id"`
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		User    struct {
			Login string `json:"login"`
		} `json:"user"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		// PullRequest is set when the issue is a pull request seen as an issue.
		PullRequest map[string]any `json:"pull_request"`
	} `json:"issue"`
}

// parseIssue reads the body of an issues event: only an opened issue fires the
// trigger. Every other action (edited, closed, labeled, transferred…) and an
// issue that is a pull request are ignored. The id of the occurrence is read
// from the signed body, as for a pull request.
func parseIssue(body []byte) (webhook.Delivery, error) {
	var e issueEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return webhook.Delivery{}, fmt.Errorf("reading the issues payload: %w", err)
	}
	if e.Action != "opened" || e.Issue.PullRequest != nil {
		return webhook.Delivery{}, webhook.ErrIgnored
	}
	i := e.Issue
	if i.ID <= 0 || e.Installation.ID <= 0 || i.Number <= 0 || e.Repository.ID <= 0 || e.Repository.FullName == "" || i.User.Login == "" || i.HTMLURL == "" {
		return webhook.Delivery{}, errors.New("the issues payload lacks issue.id, installation.id, issue.number, repository.id, repository.full_name, issue.user.login or issue.html_url")
	}
	var labels []string
	for _, l := range i.Labels {
		if l.Name != "" {
			labels = append(labels, l.Name)
		}
	}
	return webhook.Delivery{
		Subscription: strconv.FormatInt(e.Installation.ID, 10),
		Resource:     strconv.FormatInt(e.Repository.ID, 10), // what Watch records: a renamed repository keeps it
		ID:           issueIDPrefix + strconv.FormatInt(i.ID, 10),
		Type:         IssueOpenedType,
		Data: node.Values{
			"repository": e.Repository.FullName,
			"number":     float64(i.Number),
			"title":      i.Title,
			"author":     i.User.Login,
			"url":        i.HTMLURL,
			"labels":     strings.Join(labels, labelSeparator),
		},
	}, nil
}
