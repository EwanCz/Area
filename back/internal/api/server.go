package api

import (
	"context"
	"net/http"

	"github.com/EwanCz/Area/back/internal/webhook"
)

// basePath prefixes every route of back/openapi.yaml, as its server URL
// declares, so a proxy in front of the web client and the API can send /api to
// the API and everything else to the web client.
const basePath = "/api"

// Server implements the operations of back/openapi.yaml.
type Server struct {
	Receivers map[string]webhook.Receiver // by service id
	Events    EventStore                  // used only when a receiver exists
}

// NewHandler returns the HTTP handler that routes every operation of
// back/openapi.yaml, under basePath, to s.
func NewHandler(s *Server) http.Handler {
	return HandlerWithOptions(NewStrictHandler(s, []StrictMiddlewareFunc{withHeader}), StdHTTPServerOptions{BaseURL: basePath})
}

// GetHealth answers as soon as the API process serves requests. It checks no
// dependency yet.
func (s *Server) GetHealth(context.Context, GetHealthRequestObject) (GetHealthResponseObject, error) {
	return GetHealth200JSONResponse{Status: Pass}, nil
}
