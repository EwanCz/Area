package gmail

import "github.com/EwanCz/Area/back/internal/node"

// Service is Gmail, as the clients show it.
var Service = node.Service{
	ID:          "gmail",
	Name:        "Gmail",
	Description: "The emails you receive and send.",
	Auth:        node.AuthOAuth2,
}
