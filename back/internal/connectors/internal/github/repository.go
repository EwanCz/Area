package github

import (
	"errors"
	"regexp"
	"strings"

	"github.com/EwanCz/Area/back/internal/node"
)

// errTriggerNotExecuted is what Execute of a GitHub trigger returns.
var errTriggerNotExecuted = errors.New("a trigger is not executed")

// paramRepository is the parameter of every GitHub node that acts on one
// repository.
const paramRepository = "repository"

// pickerRepositories is the picker of back/openapi.yaml that offers the
// repositories of the user at GitHub.
const pickerRepositories = "github.repositories"

// repositoryParam declares paramRepository for every GitHub node that takes
// one, so that no node declares its own copy and misses the picker.
var repositoryParam = node.Param{
	Name: paramRepository, Type: node.TypeString, Required: true,
	Description: "The repository, as owner/name.", Picker: pickerRepositories,
}

// repositoryPattern is owner/name as GitHub allows them: an owner of 1 to 39
// letters, digits and hyphens that starts with a letter or a digit, a name of 1
// to 100 letters, digits, '.', '_' and '-'.
var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// validRepository reports whether s is owner/name. GitHub refuses the names
// "." and "..", which the pattern alone allows.
func validRepository(s string) bool {
	return repositoryPattern.MatchString(s) && !strings.HasSuffix(s, "/.") && !strings.HasSuffix(s, "/..")
}

// checkRepository refuses a repository given as text that is not owner/name.
// It says nothing when the parameter is missing or not text: node.CheckParams
// reports both.
func checkRepository(params node.Values) []node.FieldError {
	s, isText := params[paramRepository].(string)
	if !isText || s == "" || validRepository(s) {
		return nil
	}
	return []node.FieldError{{Param: paramRepository, Message: "is not owner/name"}}
}
