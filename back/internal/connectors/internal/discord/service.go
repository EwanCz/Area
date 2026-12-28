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

// Provider is what this package brings to the product: its service, its node
// types and its OAuth2 client.
var Provider = provider.Provider{Service: Service, Nodes: []node.Node{PostMessage{}}, OAuth2: oauth2Client}
