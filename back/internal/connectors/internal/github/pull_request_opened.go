package github

import (
	"context"
	"errors"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
)

// PullRequestOpenedType is the type Parse gives an opened pull request, and
// the trigger that waits for it.
const PullRequestOpenedType = "github.pull_request_opened"

var pullRequestOpenedDefinition = node.Definition{
	Type:        PullRequestOpenedType,
	Kind:        node.KindAction,
	Name:        "A pull request is opened",
	Description: "Starts when a pull request is opened in the repository, a draft included.",
	Params: []node.Param{
		{Name: paramRepository, Type: node.TypeString, Required: true, Description: "The repository, as owner/name."},
	},
	Keys:      []string{"author", "base_branch", "draft", "number", "repository", "title", "url"},
	Detection: node.DetectionWebhook,
}

// PullRequestOpened is the trigger github.pull_request_opened. Parse turns the
// webhook into its event; the trigger only declares it and filters by
// repository.
type PullRequestOpened struct{}

func (PullRequestOpened) Definition() node.Definition { return pullRequestOpenedDefinition }

func (PullRequestOpened) Validate(params node.Values) []node.FieldError {
	return append(node.CheckParams(pullRequestOpenedDefinition, params), checkRepository(params)...)
}

// Execute fails: the engine takes a trigger's keys from its event and never
// executes a trigger.
func (PullRequestOpened) Execute(context.Context, node.Input) (node.Values, error) {
	return nil, errors.New("a trigger is not executed")
}

// Matches reports whether data, the keys of an opened pull request, comes from
// the repository of params. GitHub's names are case-insensitive and the event
// carries them in GitHub's case.
func (PullRequestOpened) Matches(params, data node.Values) bool {
	want, _ := params[paramRepository].(string)
	got, _ := data[paramRepository].(string)
	return want != "" && strings.EqualFold(want, got)
}
