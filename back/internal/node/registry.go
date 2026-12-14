package node

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
)

// AuthMode says how a service lets the product act for a user.
type AuthMode string

const (
	AuthNone   AuthMode = "none"
	AuthOAuth2 AuthMode = "oauth2"
)

// Service describes a third-party service the nodes belong to.
type Service struct {
	ID          string // the prefix of its node types, e.g. "github"
	Name        string
	Description string
	Auth        AuthMode
}

// ValidServiceID reports whether id can be the id of a service: a lowercase
// letter, then lowercase letters, digits and _.
func ValidServiceID(id string) bool { return namePattern.MatchString(id) }

// ErrUnknownType is returned for a type id no node registered.
var ErrUnknownType = errors.New("unknown node type")

// Registry lists the services and node types of this build. NewRegistry builds
// it and nothing changes it afterwards, so any goroutine may read it.
type Registry struct {
	services []Service // by id
	byType   map[string]Node
	sorted   []Node // by type id, for listings in a stable order
}

// NewRegistry checks every service and node and returns the registry, or every
// problem found, joined: two services or node types with the same id, a node
// that fails Check, a node of a service not in services.
func NewRegistry(services []Service, nodes []Node) (*Registry, error) {
	var errs []error
	r := &Registry{byType: make(map[string]Node, len(nodes))}
	known := make(map[string]bool, len(services))
	for _, s := range services {
		switch {
		case !ValidServiceID(s.ID):
			errs = append(errs, fmt.Errorf("service id %q is not lowercase letters, digits and _", s.ID))
		case known[s.ID]:
			errs = append(errs, fmt.Errorf("service %q is registered twice", s.ID))
		case s.Name == "" || s.Description == "":
			errs = append(errs, fmt.Errorf("service %q needs a name and a description", s.ID))
		case s.Auth != AuthNone && s.Auth != AuthOAuth2:
			errs = append(errs, fmt.Errorf("service %q has the unknown auth mode %q", s.ID, s.Auth))
		default:
			r.services = append(r.services, s)
		}
		known[s.ID] = true
	}
	for _, n := range nodes {
		d := n.Definition()
		if err := Check(d); err != nil {
			errs = append(errs, err)
			continue
		}
		if !known[d.Service()] {
			errs = append(errs, fmt.Errorf("node %q: service %q is not registered", d.Type, d.Service()))
			continue
		}
		if _, dup := r.byType[d.Type]; dup {
			errs = append(errs, fmt.Errorf("node type %q is registered twice", d.Type))
			continue
		}
		r.byType[d.Type] = n
		r.sorted = append(r.sorted, n)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("node registry: %w", err)
	}
	slices.SortFunc(r.services, func(a, b Service) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(r.sorted, func(a, b Node) int { return cmp.Compare(a.Definition().Type, b.Definition().Type) })
	return r, nil
}

// Services returns every service, sorted by id.
func (r *Registry) Services() []Service { return slices.Clone(r.services) }

// Service returns the service serviceID, the one a node of type
// "<serviceID>.<name>" belongs to, and false for an unknown id.
func (r *Registry) Service(serviceID string) (Service, bool) {
	i, ok := slices.BinarySearchFunc(r.services, serviceID, func(s Service, id string) int { return cmp.Compare(s.ID, id) })
	if !ok {
		return Service{}, false
	}
	return r.services[i], true
}

// Node returns the node of type typeID, or an error wrapping ErrUnknownType.
func (r *Registry) Node(typeID string) (Node, error) {
	n, ok := r.byType[typeID]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, typeID)
	}
	return n, nil
}

// Input returns the Input n receives with params, client and logger. client is
// the shared HTTP client of the process (httpclient.New), which bounds every
// call a node makes to a third party: a nil client is an error. When the
// service of n needs OAuth2, its Token asks token for a token of that
// service, which n does not know it needs. It returns an error for a node of
// a service not registered.
func (r *Registry) Input(n Node, params Values, client *http.Client, logger *slog.Logger,
	token func(ctx context.Context, service string) (string, error)) (Input, error) {
	service := n.Definition().Service()
	svc, ok := r.Service(service)
	if !ok {
		return Input{}, fmt.Errorf("service %q is not registered", service)
	}
	if client == nil {
		return Input{}, fmt.Errorf("service %q: no HTTP client to call it with", service)
	}
	in := Input{Params: params, HTTP: client, Logger: logger}
	if svc.Auth == AuthOAuth2 {
		in.Token = func(ctx context.Context) (string, error) { return token(ctx, service) }
	}
	return in, nil
}

// Nodes returns every node, sorted by type id.
func (r *Registry) Nodes() []Node { return slices.Clone(r.sorted) }

// ServiceNodes returns the nodes of the service serviceID, sorted by type id;
// none for an unknown service.
func (r *Registry) ServiceNodes(serviceID string) []Node {
	var nodes []Node
	for _, n := range r.sorted {
		if n.Definition().Service() == serviceID {
			nodes = append(nodes, n)
		}
	}
	return nodes
}
