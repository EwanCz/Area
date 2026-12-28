// Package discord acts on Discord for a user.
package discord

import (
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/node"
)

// Service is Discord, as the clients show it.
var Service = node.Service{
	ID:          "discord",
	Name:        "Discord",
	Description: "The channel where the product posts for you.",
	Auth:        node.AuthOAuth2,
}

// Provider is what this package brings to the product: its service and its
// node types.
var Provider = provider.Provider{Service: Service, Nodes: []node.Node{PostMessage{}}}

// Scopes are what a user allows: a webhook in a channel they choose at
// Discord, which every post of the product goes through.
var Scopes = []string{"webhook.incoming"}

// Endpoints of Discord's OAuth2: the page where the user picks a server and a
// channel, and the exchange of the code and of the refresh token.
const (
	AuthURL  = "https://discord.com/oauth2/authorize"
	TokenURL = "https://discord.com/api/oauth2/token"
)
