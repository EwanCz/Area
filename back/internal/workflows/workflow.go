// Package workflows stores the workflows of the users.
package workflows

import (
	"time"

	"github.com/google/uuid"
)

// Workflow is a user's workflow as stored in the table workflows.
type Workflow struct {
	ID         uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid()"`
	UserID     uuid.UUID  `gorm:"type:uuid"`
	Name       string     // 1 to 100 characters, checked by the table
	Enabled    bool       // false for a new workflow, until its user enables it
	Definition Definition `gorm:"serializer:json"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Definition is the shape of a workflow: a trigger, the reactions that follow
// it, then at most one condition whose two branches end the workflow. The
// shape alone rules out a chain that forks, a second condition field and
// branches that merge; Validate checks the rest, such as the kind of node
// each step holds.
type Definition struct {
	Trigger   Step       `json:"trigger"`
	Reactions []Step     `json:"reactions,omitzero"`
	Condition *Condition `json:"condition,omitempty"`
}

// Step is one node of a workflow.
type Step struct {
	ID     string         `json:"id"`              // what later steps reference: {{ <id>.<key> }}
	Type   string         `json:"type"`            // a type id of the node registry
	Params map[string]any `json:"params,omitzero"` // as encoding/json decodes them
}

// Condition is the step that chooses a branch: Then when its node publishes
// true under the key "result", Else otherwise.
type Condition struct {
	Step
	Then []Step `json:"then,omitzero"`
	Else []Step `json:"else,omitzero"`
}
