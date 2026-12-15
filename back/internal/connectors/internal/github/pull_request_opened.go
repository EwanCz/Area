package github

import (
	"context"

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
		repositoryParam,
	},
	Keys:      []string{"author", "base_branch", "draft", "number", "repository", "title", "url"},
	Detection: node.DetectionWebhook,
}

// PullRequestOpened is the trigger github.pull_request_opened. Parse turns the
// webhook into its event; the trigger declares it, and Watch finds the
// repository an enabled workflow watches.
type PullRequestOpened struct {
	baseURL string // of the GitHub API; empty means defaultAPI, tests set a fake
}

func (PullRequestOpened) Definition() node.Definition { return pullRequestOpenedDefinition }

func (PullRequestOpened) Validate(params node.Values) []node.FieldError {
	return validateRepositoryTrigger(pullRequestOpenedDefinition, params)
}

// Watch and Recheck check the repository the trigger names, see watchRepository
// and recheckRepository.
func (t PullRequestOpened) Watch(ctx context.Context, in node.Input) (node.Watch, error) {
	return watchRepository(ctx, in, t.baseURL)
}

func (t PullRequestOpened) Recheck(ctx context.Context, in node.Input, w node.Watch) error {
	return recheckRepository(ctx, in, t.baseURL, w)
}

// Execute fails: the engine takes a trigger's keys from its event and never
// executes a trigger.
func (PullRequestOpened) Execute(context.Context, node.Input) (node.Values, error) {
	return nil, errTriggerNotExecuted
}
