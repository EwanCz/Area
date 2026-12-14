package github

import "github.com/EwanCz/Area/back/internal/node"

// Service is GitHub, as the clients show it.
var Service = node.Service{
	ID:          "github",
	Name:        "GitHub",
	Description: "Pull requests and issues of your repositories.",
	Auth:        node.AuthOAuth2,
}
