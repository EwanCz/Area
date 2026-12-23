package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// PushType is the type Parse gives a push to a branch, and the trigger that
// waits for it.
const PushType = "github.push"

const (
	paramBranch = "branch"
	// maxBranchRunes bounds the branch a user types: it is stored with the
	// workflow. Git refuses a reference longer than 255 bytes on most file
	// systems. Provisional.
	maxBranchRunes = 255
	// maxMessageRunes bounds the commit message a push publishes: it is chosen
	// by a third party and stored in the event. Provisional.
	maxMessageRunes = 1000
	branchPrefix    = "refs/heads/"
)

var pushDefinition = node.Definition{
	Type:        PushType,
	Kind:        node.KindAction,
	Name:        "A push on a branch",
	Description: "Starts when someone pushes to a branch of the repository: one run per push, not per commit. Deleting a branch and pushing a tag start nothing.",
	Params: []node.Param{
		repositoryParam,
		{
			Name: paramBranch, Type: node.TypeString,
			Description: "The exact name of the branch, such as main or release/1.0. Empty for every branch.",
		},
	},
	Keys:      []string{"branch", "commit_count", "compare_url", "head_message", "head_sha", "pusher", "repository"},
	Detection: node.DetectionWebhook,
}

// Push is the trigger github.push. Parse turns the webhook into its event;
// the trigger declares it, Matches keeps the branch the user chose, and Watch
// finds the repository an enabled workflow watches.
type Push struct {
	baseURL string // of the GitHub API; empty means defaultAPI, tests set a fake
}

func (Push) Definition() node.Definition { return pushDefinition }

func (Push) Validate(params node.Values) []node.FieldError {
	errs := append(node.CheckParams(pushDefinition, params), checkRepository(params)...)
	if branch, isText := params[paramBranch].(string); isText && utf8.RuneCountInString(branch) > maxBranchRunes {
		errs = append(errs, node.FieldError{Param: paramBranch, Message: "is longer than " + strconv.Itoa(maxBranchRunes) + " characters"})
	}
	return errs
}

// Execute fails: the engine takes a trigger's keys from its event and never
// executes a trigger.
func (Push) Execute(context.Context, node.Input) (node.Values, error) {
	return nil, errors.New("a trigger is not executed")
}

// Matches reports whether the push is to the branch of params, compared
// exactly: an empty or missing branch matches every branch.
func (Push) Matches(params, data node.Values) bool {
	branch, _ := params[paramBranch].(string)
	return branch == "" || branch == data["branch"]
}

func (t Push) Watch(ctx context.Context, in node.Input) (node.Watch, error) {
	return watchRepository(ctx, in, t.baseURL)
}

func (t Push) Recheck(ctx context.Context, in node.Input, w node.Watch) error {
	return recheckRepository(ctx, in, t.baseURL, w)
}

// pushEvent holds the members of a push payload the product reads.
type pushEvent struct {
	Ref          string `json:"ref"`
	After        string `json:"after"`
	Deleted      bool   `json:"deleted"`
	Compare      string `json:"compare"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
	Pusher struct {
		Name string `json:"name"`
	} `json:"pusher"`
	// Commits is only counted: its members are skipped, not read. GitHub caps it.
	Commits    []struct{} `json:"commits"`
	HeadCommit *struct {
		Message string `json:"message"`
	} `json:"head_commit"` // null when the push deletes the branch
}

// parsePush reads a push payload. A deleted branch and a tag are ignored. The
// id of the occurrence is the repository, the reference and the commit it now
// points at: a redelivery has the same, and GitHub gives a push no id of its
// own. Pushing the same commit to the same branch again, after it moved away,
// is therefore the same occurrence.
func parsePush(body []byte) (webhook.Delivery, error) {
	var e pushEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return webhook.Delivery{}, fmt.Errorf("reading the push payload: %w", err)
	}
	branch, isBranch := strings.CutPrefix(e.Ref, branchPrefix)
	if e.Ref != "" && !isBranch || e.Deleted {
		return webhook.Delivery{}, webhook.ErrIgnored
	}
	if branch == "" || e.After == "" || e.Installation.ID <= 0 || e.Repository.ID <= 0 || e.Repository.FullName == "" || e.Pusher.Name == "" || e.Compare == "" {
		return webhook.Delivery{}, errors.New("the push payload lacks ref, after, compare, installation.id, repository.id, repository.full_name or pusher.name")
	}
	var message string
	if e.HeadCommit != nil {
		message = e.HeadCommit.Message
	}
	return webhook.Delivery{
		Subscription: strconv.FormatInt(e.Installation.ID, 10),
		Resource:     strconv.FormatInt(e.Repository.ID, 10),
		ID:           strconv.FormatInt(e.Repository.ID, 10) + ":" + e.Ref + "@" + e.After,
		Type:         PushType,
		Data: node.Values{
			"repository":   e.Repository.FullName,
			"branch":       branch,
			"pusher":       e.Pusher.Name,
			"commit_count": float64(len(e.Commits)),
			"head_message": node.PublishedText(message, maxMessageRunes),
			"head_sha":     e.After,
			"compare_url":  e.Compare,
		},
	}, nil
}
