// Package core holds the nodes that belong to the product itself and need no
// third-party service.
package core

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/node"
)

// ServiceID is the prefix of every node type of this package.
const ServiceID = "core"

// Service is the pseudo-service the core nodes belong to: it needs no account.
var Service = node.Service{
	ID:          ServiceID,
	Name:        "Core",
	Description: "Nodes built into the product, such as the condition.",
	Auth:        node.AuthNone,
}

// Provider is what this package brings to the product: its service and its
// node types.
var Provider = provider.Provider{Service: Service, Nodes: []node.Node{Condition{}}}

// The operators of the condition, see docs/decisions/0009.
const (
	OpEquals         = "equals"
	OpNotEquals      = "not_equals"
	OpContains       = "contains"
	OpStartsWith     = "starts_with"
	OpEndsWith       = "ends_with"
	OpGreaterThan    = "greater_than"
	OpLessThan       = "less_than"
	OpGreaterOrEqual = "greater_or_equal"
	OpLessOrEqual    = "less_or_equal"
	OpIsEmpty        = "is_empty"
)

var operators = []string{
	OpEquals, OpNotEquals, OpContains, OpStartsWith, OpEndsWith,
	OpGreaterThan, OpLessThan, OpGreaterOrEqual, OpLessOrEqual, OpIsEmpty,
}

const (
	paramLeft     = "left"
	paramOperator = "operator"
	paramRight    = "right"
)

var conditionDefinition = node.Definition{
	Type:        ServiceID + ".condition",
	Kind:        node.KindCondition,
	Name:        "Condition",
	Description: "Compares two values and sends the run down the then or the else branch.",
	Params: []node.Param{
		{Name: paramLeft, Type: node.TypeAny, Required: true, Description: "The value to test."},
		{Name: paramOperator, Type: node.TypeString, Required: true, Description: "How to compare the two values.", Options: operators},
		// Required by Validate for every operator but is_empty, so not here.
		{Name: paramRight, Type: node.TypeAny, Description: "The value to compare with; unused by is_empty."},
	},
	Keys: []string{node.ResultKey},
}

// Condition is the node core.condition. It never guesses: when it cannot
// compare, Execute fails, so a run never takes a branch by accident.
type Condition struct{}

func (Condition) Definition() node.Definition { return conditionDefinition }

// Validate refuses an unknown operator (one not in the options of the
// parameter) and a missing right operand, but not two operands of different
// types: either may still be a {{ }} reference at save time.
func (Condition) Validate(params node.Values) []node.FieldError {
	errs := node.CheckParams(conditionDefinition, params)
	name, _ := params[paramOperator].(string)
	if !slices.Contains(operators, name) {
		return errs // CheckParams already refused it: missing or not an option
	}
	if name != OpIsEmpty && node.Missing(params, paramRight) {
		errs = append(errs, node.FieldError{Param: paramRight, Message: "is required"})
	}
	return errs
}

func (Condition) Execute(_ context.Context, in node.Input) (node.Values, error) {
	op, ok := in.Params[paramOperator].(string)
	if !ok {
		return nil, fmt.Errorf("%s is missing or not a string", paramOperator)
	}
	if !slices.Contains(operators, op) {
		return nil, fmt.Errorf("unknown operator %q", op)
	}
	left, err := operand(in.Params, paramLeft)
	if err != nil {
		return nil, err
	}
	if op == OpIsEmpty {
		s, ok := left.(string)
		if !ok {
			return nil, fmt.Errorf("%s needs a string, got %s", op, typeName(left))
		}
		return result(s == ""), nil
	}
	right, err := operand(in.Params, paramRight)
	if err != nil {
		return nil, err
	}
	got, err := compare(op, left, right)
	if err != nil {
		return nil, err
	}
	return result(got), nil
}

func result(b bool) node.Values { return node.Values{node.ResultKey: b} }

// operand returns the value of param, refusing an absent one and a Go type the
// engine never produces (an int would silently never equal a float64). It does
// not use node.Missing: an empty string is a real operand here, for is_empty
// and equals.
func operand(params node.Values, param string) (any, error) {
	v, ok := params[param]
	if !ok || v == nil {
		return nil, fmt.Errorf("%s is missing", param)
	}
	if _, ok := node.TypeOf(v); !ok {
		return nil, fmt.Errorf("%s has the unsupported type %T", param, v)
	}
	return v, nil
}

// typeName names the type of an operand already checked by operand.
func typeName(v any) string {
	t, _ := node.TypeOf(v)
	return string(t)
}

// compare applies op to two operands already known to be string, float64 or
// bool, and fails when their types do not fit op.
func compare(op string, left, right any) (bool, error) {
	lt, rt := typeName(left), typeName(right)
	switch op {
	case OpEquals, OpNotEquals:
		if lt != rt {
			return false, fmt.Errorf("%s needs two values of the same type, got %s and %s", op, lt, rt)
		}
		return (left == right) == (op == OpEquals), nil
	case OpContains, OpStartsWith, OpEndsWith:
		l, lok := left.(string)
		r, rok := right.(string)
		if !lok || !rok {
			return false, fmt.Errorf("%s needs strings, got %s and %s", op, lt, rt)
		}
		switch op {
		case OpContains:
			return strings.Contains(l, r), nil
		case OpStartsWith:
			return strings.HasPrefix(l, r), nil
		default:
			return strings.HasSuffix(l, r), nil
		}
	default: // the four order comparisons
		l, lok := left.(float64)
		r, rok := right.(float64)
		if !lok || !rok {
			return false, fmt.Errorf("%s needs numbers, got %s and %s", op, lt, rt)
		}
		switch op {
		case OpGreaterThan:
			return l > r, nil
		case OpLessThan:
			return l < r, nil
		case OpGreaterOrEqual:
			return l >= r, nil
		default:
			return l <= r, nil
		}
	}
}
