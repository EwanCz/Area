package session_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
)

// publicOperations must name exactly the operations openapi.yaml marks
// `security: []`, in the case the generated code gives them.
func TestPublicOperationsAreThoseOpenAPIDeclaresPublic(t *testing.T) {
	doc := apitest.LoadDescription(t, "../../../../openapi.yaml")
	var want []string
	for _, item := range doc.Paths.Map() {
		for _, op := range item.Operations() {
			if op.Security != nil && len(*op.Security) == 0 {
				want = append(want, strings.ToUpper(op.OperationID[:1])+op.OperationID[1:])
			}
		}
	}
	var got []string
	for id := range session.PublicOperations {
		got = append(got, id)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("publicOperations = %v, want the operations with security: [] %v", got, want)
	}
}
