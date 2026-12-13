package session_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
)

// Each list must name exactly the operations openapi.yaml marks so, in the
// case the generated code gives them.
func TestOperationsWithoutASessionAreThoseOpenAPIDeclares(t *testing.T) {
	doc := apitest.LoadDescription(t, "../../../../openapi.yaml")
	for name, tt := range map[string]struct {
		got  map[string]bool
		want func(openapi3.SecurityRequirements) bool
	}{
		"public, security: []": {session.PublicOperations, func(s openapi3.SecurityRequirements) bool { return len(s) == 0 }},
		"optional, security: [session, {}]": {session.OptionalOperations, func(s openapi3.SecurityRequirements) bool {
			return slices.ContainsFunc(s, func(r openapi3.SecurityRequirement) bool { return len(r) == 0 })
		}},
	} {
		var want []string
		for _, item := range doc.Paths.Map() {
			for _, op := range item.Operations() {
				if op.Security != nil && tt.want(*op.Security) {
					want = append(want, strings.ToUpper(op.OperationID[:1])+op.OperationID[1:])
				}
			}
		}
		slices.Sort(want)
		if got := slices.Sorted(maps.Keys(tt.got)); !slices.Equal(got, want) {
			t.Errorf("operations %s: the code has %v, openapi.yaml %v", name, got, want)
		}
	}
}
