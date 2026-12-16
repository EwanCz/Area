// Package about describes the services and nodes of this build.
package about

import (
	"bytes"
	"context"
	"slices"

	"github.com/EwanCz/Area/back"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/node"
)

// Handler implements the service-discovery operation and serves the
// description of the API.
type Handler struct{}

// GetAbout answers the catalogue of services, generated from the node registry.
func (Handler) GetAbout(context.Context, api.GetAboutRequestObject) (api.GetAboutResponseObject, error) {
	services, err := GenerateServices()
	response := api.GetAbout200JSONResponse{Version: GetVersion()}

	if err != nil {
		return response, err
	}
	response.Services = services

	return response, nil
}

func GetVersion() string {
	return "1.0"
}

// GenerateServices returns every service of the build with its nodes, in the
// order the registry sorts them, or the problem that stops the registry from
// being built.
func GenerateServices() ([]api.AboutService, error) {
	registry, err := connectors.Registry()
	if err != nil {
		return nil, err
	}

	registered := registry.Services()
	services := make([]api.AboutService, 0, len(registered))
	for _, s := range registered {
		services = append(services, api.AboutService{
			Id:          s.ID,
			Name:        s.Name,
			Description: s.Description,
			Auth:        api.AboutServiceAuth(s.Auth),
			Nodes:       serviceNodes(registry, s.ID),
		})
	}

	return services, nil
}

// serviceNodes describes the nodes of the service serviceID, in the order the
// registry sorts them.
func serviceNodes(registry *node.Registry, serviceID string) []api.AboutNode {
	nodes := registry.ServiceNodes(serviceID)
	described := make([]api.AboutNode, 0, len(nodes))
	for _, n := range nodes {
		described = append(described, describe(n.Definition()))
	}

	return described
}

// describe returns the node type d as the document describes it.
func describe(d node.Definition) api.AboutNode {
	described := api.AboutNode{
		Type:        d.Type,
		Kind:        api.AboutNodeKind(d.Kind),
		Name:        d.Name,
		Description: d.Description,
		Params:      make([]api.AboutParam, 0, len(d.Params)),
		Keys:        append(make([]string, 0, len(d.Keys)), d.Keys...),
	}
	for _, p := range d.Params {
		param := api.AboutParam{
			Name:        p.Name,
			Type:        api.AboutParamType(p.Type),
			Required:    p.Required,
			Secret:      p.Secret,
			Description: p.Description,
		}
		// The contract makes options absent for free text, never empty.
		if p.Options != nil {
			options := slices.Clone(p.Options)
			param.Options = &options
		}
		// Absent for a parameter the builder offers nothing for.
		if p.Picker != "" {
			picker := api.AboutParamPicker(p.Picker)
			param.Picker = &picker
		}
		described.Params = append(described.Params, param)
	}
	// Only a trigger announces how it learns that its event happened; the
	// contract makes the member absent for the other kinds, and the registry
	// refuses to build a node that declares one it should not have.
	if d.Kind == node.KindAction {
		detection := api.AboutNodeDetection(d.Detection)
		described.Detection = &detection
	}

	return described
}

// GetDescription answers back/openapi.yaml as it was embedded in the binary.
func (Handler) GetDescription(context.Context, api.GetDescriptionRequestObject) (api.GetDescriptionResponseObject, error) {
	return api.GetDescription200ApplicationyamlResponse{
		Body:          bytes.NewReader(back.Description),
		ContentLength: int64(len(back.Description)),
	}, nil
}
