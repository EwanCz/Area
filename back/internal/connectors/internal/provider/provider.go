// Package provider holds the Provider type and the Env its configuration is
// read through. It is a leaf package that imports only node, connections,
// webhook and the OAuth2 library, none of which imports a service: connectors
// imports every service package, so a service package that imported connectors
// for the type would make an import cycle.
package provider

import (
	"net/http"

	"golang.org/x/oauth2"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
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
// client, the revoker and the webhook receiver are such fields; the pickers of a
// service follow as fields of this struct.
type Provider struct {
	Service node.Service
	Nodes   []node.Node
	// OAuth2 is the OAuth2 client of the service, nil for a service that needs
	// no account of the user, such as core.
	OAuth2 *OAuth2
	// Receiver returns the receiver of the webhooks of the service, given the
	// secret they are signed with, which is read from <OAuth2.Prefix>_WEBHOOK_SECRET
	// (see Env.WebhookSecret); nil for a service that pushes no event. The
	// constructor is called only with a secret that is not empty. A provider
	// with a Receiver declares an OAuth2 client, which holds the prefix: a
	// webhook is how a service tells the product about an account the user
	// connected.
	Receiver func(secret string) webhook.Receiver
	// Revoker is how the service revokes the tokens of a user; nil for a
	// service that has no revocation, or none that is needed.
	Revoker *Revoker
}

// Revoker builds the connections.Revoker of a service. It is a struct and not
// a bare constructor because the descriptor must say whether the service needs
// the application the product registered there to revoke a token: GitHub and
// Discord authenticate the call with it, Google asks for none, and the OAuth2
// client alone cannot tell them apart, since Gmail has one too. A flag beside
// the constructor keeps that in the declaration, where the list of providers
// reads it, and not in a loop that would name services.
type Revoker struct {
	// NeedsApp is true when the revocation is authenticated with the id and
	// the secret of the application (see Env.App, read with OAuth2.Prefix):
	// the service then has no revoker while either is missing, and a token it
	// issued stays valid at the provider until its owner ends it there.
	NeedsApp bool
	// New returns the revoker, which calls the provider with client, the shared
	// client of the process, already made to follow no redirect. id and secret
	// are the application's when NeedsApp, and empty otherwise. The result may
	// implement connections.Discarder too.
	New func(id, secret string, client *http.Client) connections.Revoker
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
