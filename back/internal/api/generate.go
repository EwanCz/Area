// Package api holds the HTTP server generated from back/openapi.yaml and
// the handlers that implement it.
package api

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../openapi.yaml
