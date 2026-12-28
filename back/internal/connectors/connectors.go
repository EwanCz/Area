// Package connectors lists every service and node type of the product. It is
// the only code that names them: adding a node type adds its line here and
// changes nothing in the engine.
package connectors

import (
	"github.com/EwanCz/Area/back/internal/connectors/core"
	"github.com/EwanCz/Area/back/internal/connectors/internal/discord"
	"github.com/EwanCz/Area/back/internal/connectors/internal/github"
	"github.com/EwanCz/Area/back/internal/connectors/internal/gmail"
	"github.com/EwanCz/Area/back/internal/node"
)

// services and nodes are listed by hand, never discovered at run time.
var (
	services = []node.Service{core.Service, discord.Service, github.Service, gmail.Service}
	nodes    = []node.Node{core.Condition{}, discord.PostMessage{}, github.PullRequestOpened{}, github.IssueOpened{}, github.CommentPullRequest{}, github.CreateIssue{}, gmail.NewSendEmail(), gmail.NewEmailReceived()}
)

// Registry builds the registry of this build. The api and the worker call it
// when they start, and refuse to start when it fails.
func Registry() (*node.Registry, error) {
	return node.NewRegistry(services, nodes)
}
