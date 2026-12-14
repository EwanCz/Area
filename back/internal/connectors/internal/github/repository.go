package github

import (
	"regexp"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
)

// paramRepository is the parameter of every GitHub node that acts on one
// repository.
const paramRepository = "repository"

// repositoryPattern is owner/name as GitHub allows them: an owner of 1 to 39
// letters, digits and hyphens that starts with a letter or a digit, a name of 1
// to 100 letters, digits, '.', '_' and '-'.
var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// validRepository reports whether s is owner/name. GitHub refuses the names
// "." and "..", which the pattern alone allows.
func validRepository(s string) bool {
	return repositoryPattern.MatchString(s) && !strings.HasSuffix(s, "/.") && !strings.HasSuffix(s, "/..")
}

// checkRepository refuses a repository parameter that is not owner/name, a
// value of another type included. It says nothing when the parameter is
// missing: node.CheckParams reports a required one.
func checkRepository(params node.Values) []node.FieldError {
	if node.Missing(params, paramRepository) {
		return nil
	}
	if s, _ := params[paramRepository].(string); validRepository(s) {
		return nil
	}
	return []node.FieldError{{Param: paramRepository, Message: "is not owner/name"}}
}
