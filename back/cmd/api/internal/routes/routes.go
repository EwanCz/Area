// Package routes holds one package per group of operations of back/openapi.yaml.
package routes

// BasePath prefixes every route of back/openapi.yaml, as its server URL
// declares, so a proxy in front of the web client and the API can send /api to
// the API and everything else to the web client.
const BasePath = "/api"
