// Package provider holds the Provider type. It is a leaf package that imports
// only node: connectors imports every service package, so a service package
// that imported connectors for the type would make an import cycle.
package provider

import "github.com/EwanCz/Area/back/internal/node"

// Provider is everything one service brings to the product: the service as the
// clients show it, and its node types. Each service package exports one, and
// connectors lists them.
//
// It is a struct of optional fields, never an interface with an optional
// interface per capability (as node.Watcher is for a node): the whole list of
// providers reads in one place, a capability a service lacks is a nil field
// rather than a type assertion that fails at run time, and a new capability is
// one more field that the compiler lets every provider leave empty. The steps
// that follow add the OAuth2 client, the revoker, the webhook receiver and the
// pickers of a service as fields of this struct.
type Provider struct {
	Service node.Service
	Nodes   []node.Node
}
