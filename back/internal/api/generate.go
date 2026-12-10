// Package api holds the HTTP server generated from back/openapi.yaml. The
// handlers that implement it are in back/cmd/api/internal.
package api

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../openapi.yaml
