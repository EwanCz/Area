package github

import (
	"errors"

	"github.com/EwanCz/Area/back/internal/node"
)

// repositoryParam is the parameter of every GitHub node that acts on one
// repository.
var repositoryParam = node.Param{Name: paramRepository, Type: node.TypeString, Required: true, Description: "The repository, as owner/name."}

// errTriggerNotExecuted is what Execute of a trigger returns: the engine takes
// a trigger's keys from its event and never executes a trigger.
var errTriggerNotExecuted = errors.New("a trigger is not executed")

// validateRepositoryTrigger checks the parameters of a trigger whose only one
// is the repository: it refuses a literal that is not owner/name, a number or a
// {{ }} reference included.
func validateRepositoryTrigger(def node.Definition, params node.Values) []node.FieldError {
	return append(node.CheckParams(def, params), checkRepository(params)...)
}

// paramCheck is one check of Execute on a parameter, which Validate also runs
// on a value written as is.
type paramCheck struct {
	param string
	check func(any) error
}

// validateParams is the Validate of a reaction: node.CheckParams, then each
// check on the parameters CheckParams accepted. A value holding a {{ }}
// reference is left to Execute, once resolved; workflows.Validate checks the
// reference itself. A parameter that is absent is not checked: CheckParams
// refuses it when it is required.
func validateParams(def node.Definition, params node.Values, checks []paramCheck) []node.FieldError {
	errs := node.CheckParams(def, params)
	refused := make(map[string]bool, len(errs))
	for _, e := range errs {
		refused[e.Param] = true
	}
	for _, c := range checks {
		v, given := params[c.param]
		if s, isText := v.(string); !given || refused[c.param] || isText && node.HasReference(s) {
			continue // CheckParams already refused it, or it is optional and absent, or Execute checks it
		}
		if err := c.check(v); err != nil {
			errs = append(errs, node.FieldError{Param: c.param, Message: err.Error()})
		}
	}
	return errs
}
