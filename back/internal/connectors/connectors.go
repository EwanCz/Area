// Package connectors lists every service of the product, each with its node
// types. It is the only code that names the services: adding a service adds
// its line here and changes nothing in the engine.
package connectors

import (
	"github.com/EwanCz/Area/back/internal/connectors/core"
	"github.com/EwanCz/Area/back/internal/connectors/internal/discord"
	"github.com/EwanCz/Area/back/internal/connectors/internal/github"
	"github.com/EwanCz/Area/back/internal/connectors/internal/gmail"
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/node"
)

// providers is listed by hand, never discovered at run time: the list is the
// whole code this build can run, so a node type cannot appear from a plugin or
// a file the reviewer never read (ENG-EXT: no dynamic loading of third party
// code). The order does not matter: the registry sorts by id.
var providers = []provider.Provider{core.Provider, discord.Provider, github.Provider, gmail.Provider}

// Registry builds the registry of this build. The api and the worker call it
// when they start, and refuse to start when it fails.
func Registry() (*node.Registry, error) {
	return registryOf(providers)
}

// registryOf builds the registry of list. node.NewRegistry checks the services
// and the nodes, whichever provider holds them: two providers of the same
// service, or a node of a service no provider declares, are refused there.
func registryOf(list []provider.Provider) (*node.Registry, error) {
	services, nodes := flatten(list)
	return node.NewRegistry(services, nodes)
}

// flatten returns the services and the nodes of list, in the order of list.
func flatten(list []provider.Provider) ([]node.Service, []node.Node) {
	var services []node.Service
	var nodes []node.Node
	for _, p := range list {
		services = append(services, p.Service)
		nodes = append(nodes, p.Nodes...)
	}
	return services, nodes
}
