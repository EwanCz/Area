// Package back embeds openapi.yaml, the contract of the HTTP API, so the api
// binary serves the very file it was built from.
package back

import _ "embed"

// Description is back/openapi.yaml as it was when the binary was built.
//
//go:embed openapi.yaml
var Description []byte
