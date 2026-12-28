package github

import (
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/node"
)

// Service is GitHub, as the clients show it.
var Service = node.Service{
	ID:          "github",
	Name:        "GitHub",
	Description: "Pull requests and issues of your repositories.",
	Auth:        node.AuthOAuth2,
}

// Provider is what this package brings to the product: its service and its
// node types.
var Provider = provider.Provider{Service: Service, Nodes: []node.Node{PullRequestOpened{}, IssueOpened{}, CommentPullRequest{}, CreateIssue{}}}
