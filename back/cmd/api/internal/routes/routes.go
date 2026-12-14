// Package routes holds one package per group of operations of back/openapi.yaml.
package routes

import (
	"fmt"
	"net/http"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/internal/api"
)

// BasePath prefixes every route of back/openapi.yaml, as its server URL
// declares, so a proxy in front of the web client and the API can send /api to
// the API and everything else to the web client.
const BasePath = "/api"

// The page of a list: defaultPageSize items when the client sets no limit, at
// most maxPageSize, as back/openapi.yaml documents for every list.
const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// Page returns the limit and the offset of the page a list operation asks for,
// either of them nil when the client left it out, or the 400 that refuses them.
func Page(limit, offset *int) (int, int, error) {
	l, o := defaultPageSize, 0
	if limit != nil {
		l = *limit
	}
	if offset != nil {
		o = *offset
	}
	// The generated code checks the type of a parameter, not its range.
	if l < 1 || l > maxPageSize || o < 0 {
		return 0, 0, problem.New(http.StatusBadRequest, api.CodeRequestInvalidParameter,
			fmt.Sprintf("limit is 1 to %d, and offset 0 or more.", maxPageSize))
	}
	return l, o, nil
}
