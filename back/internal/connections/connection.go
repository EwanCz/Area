// Package connections stores the services the users connected, and says which
// services a workflow lacks.
package connections

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Connection is a service a user connected, as stored in the table
// connections. Its tokens are never sent to a client nor logged.
type Connection struct {
	UserID       uuid.UUID  `gorm:"type:uuid;primaryKey"`
	Service      string     `gorm:"primaryKey"` // a service id of the node registry
	AccessToken  string     `json:"-"`
	RefreshToken *string    `json:"-"` // nil when the provider issued none
	ExpiresAt    *time.Time // of the access token; nil when it does not expire
	Scopes       string
	BrokenReason *string // a code clients translate; nil while the connection works
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Reason is why a service blocks a workflow, a code clients translate.
type Reason string

const (
	// ReasonMissing: the user has not connected the service.
	ReasonMissing Reason = "connection.missing"
	// ReasonBroken: the connection stopped working, the user must connect again.
	ReasonBroken Reason = "connection.broken"
)

// Block is a service that keeps a workflow from running.
type Block struct {
	Service string
	Reason  Reason
}

// ErrBlocked is returned for a workflow that cannot run because of the
// connections of its user.
var ErrBlocked = errors.New("workflow blocked")

// Blocks returns the services, among those a workflow needs, that connected
// lacks or holds broken, in the order of services.
func Blocks(connected []Connection, services []string) []Block {
	var blocks []Block
	for _, service := range services {
		i := slices.IndexFunc(connected, func(c Connection) bool { return c.Service == service })
		switch {
		case i < 0:
			blocks = append(blocks, Block{service, ReasonMissing})
		case connected[i].BrokenReason != nil:
			blocks = append(blocks, Block{service, ReasonBroken})
		}
	}
	return blocks
}

// blockedError returns nil without any block, or an error wrapping ErrBlocked
// that names each one.
func blockedError(blocks []Block) error {
	if len(blocks) == 0 {
		return nil
	}
	names := make([]string, len(blocks))
	for i, b := range blocks {
		names[i] = b.Service + ": " + string(b.Reason)
	}
	return fmt.Errorf("%w: %s", ErrBlocked, strings.Join(names, ", "))
}
