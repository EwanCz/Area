// Package health tells whether the API process is up.
package health

import (
	"context"

	"github.com/EwanCz/Area/back/internal/api"
)

// Handler implements the health operation.
type Handler struct{}

// GetHealth answers as soon as the API process serves requests. It checks no
// dependency yet.
func (Handler) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.Pass}, nil
}
