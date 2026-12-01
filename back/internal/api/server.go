package api

import (
	"context"
	"net/http"
)

// Server implements the operations of back/openapi.yaml.
type Server struct{}

// NewHandler returns the HTTP handler that routes every operation of
// back/openapi.yaml to s.
func NewHandler(s *Server) http.Handler {
	return Handler(NewStrictHandler(s, nil))
}

// GetHealth answers as soon as the API process serves requests. It checks no
// dependency yet.
func (s *Server) GetHealth(context.Context, GetHealthRequestObject) (GetHealthResponseObject, error) {
	return GetHealth200JSONResponse{Status: Pass}, nil
}
