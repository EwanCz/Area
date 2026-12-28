package gmail

import (
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/node"
)

// Service is Gmail, as the clients show it.
var Service = node.Service{
	ID:          "gmail",
	Name:        "Gmail",
	Description: "The emails you receive and send.",
	Auth:        node.AuthOAuth2,
}

// Provider is what this package brings to the product: its service, its node
// types, its OAuth2 client and its revoker.
var Provider = provider.Provider{Service: Service, Nodes: []node.Node{NewSendEmail(), NewEmailReceived()}, OAuth2: oauth2Client, Revoker: revoker}
