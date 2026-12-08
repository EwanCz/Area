package api

import (
	"context"
	"net/http"

	"github.com/EwanCz/Area/back/cmd/api/internal/about"
	"github.com/EwanCz/Area/back/internal/api"
)

// basePath prefixes every route of back/openapi.yaml, as its server URL
// declares, so a proxy in front of the web client and the API can send /api to
// the API and everything else to the web client.
const basePath = "/api"

// Server implements the operations of back/openapi.yaml.
type Server struct{}

// NewHandler returns the HTTP handler that routes every operation of
// back/openapi.yaml, under basePath, to s.
func NewHandler(s *Server) http.Handler {
	return api.HandlerWithOptions(api.NewStrictHandler(s, nil), api.StdHTTPServerOptions{BaseURL: basePath})
}

// GetHealth answers as soon as the API process serves requests. It checks no
// dependency yet.
func (s *Server) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.Pass}, nil
}

func (s *Server) GetAbout(context.Context, api.GetAboutRequestObject) (api.GetAboutResponseObject, error) {
	services, err := about.GenerateServices()
	response := api.GetAbout200JSONResponse{Version: about.GetVersion()}

	if err != nil {
		return response, err
	}
	response.Services = services

	return response, nil
}
