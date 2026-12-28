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

// Provider is what this package brings to the product: its service, its node
// types, its OAuth2 client, its webhook receiver and its revoker.
var Provider = provider.Provider{
	Service:  Service,
	Nodes:    []node.Node{PullRequestOpened{}, IssueOpened{}, CommentPullRequest{}, CreateIssue{}},
	OAuth2:   oauth2Client,
	Receiver: receiver,
	Revoker:  revoker,
}
