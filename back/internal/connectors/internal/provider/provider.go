// Package provider holds the Provider type and the Env its configuration is
// read through. It is a leaf package that imports only node and the OAuth2
// library: connectors imports every service package, so a service package that
// imported connectors for the type would make an import cycle.
package provider

import (
	"golang.org/x/oauth2"

	"github.com/EwanCz/Area/back/internal/node"
)

// Provider is everything one service brings to the product: the service as the
// clients show it, and its node types. Each service package exports one, and
// connectors lists them.
//
// It is a struct of optional fields, never an interface with an optional
// interface per capability (as node.Watcher is for a node): the whole list of
// providers reads in one place, a capability a service lacks is a nil field
// rather than a type assertion that fails at run time, and a new capability is
// one more field that the compiler lets every provider leave empty. The OAuth2
// client is the first such field; the revoker, the webhook receiver and the
// pickers of a service follow as fields of this struct.
type Provider struct {
	Service node.Service
	Nodes   []node.Node
	// OAuth2 is the OAuth2 client of the service, nil for a service that needs
	// no account of the user, such as core.
	OAuth2 *OAuth2
}

// OAuth2 is what is specific to a service in its OAuth2 client: where it sends
// the user and what it asks, and the prefix of the variables that hold the
// application the product registered there. connectors.OAuth2Configs turns it
// into an oauth2.Config when that application is configured.
type OAuth2 struct {
	// Prefix starts the names of the variables of the application:
	// <Prefix>_CLIENT_ID, <Prefix>_CLIENT_SECRET (see Env.App) and
	// <Prefix>_REDIRECT_URL. It is unique to the service and not empty.
	Prefix string
	// Endpoint holds the addresses of the provider, with whatever the
	// authorization address needs to carry. Its AuthStyle is left to the
	// client, which sets it for every service.
	Endpoint oauth2.Endpoint
	// Scopes are what the product asks the user to allow, the narrowest that
	// its nodes need; nil for a provider whose permissions are set elsewhere.
	Scopes []string
}
