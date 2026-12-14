// Package webhook is the contract between the route that receives webhooks and
// the connectors of the services that send them.
package webhook

import (
	"errors"
	"net/http"

	"github.com/EwanCz/Area/back/internal/node"
)

// Delivery is what a webhook reports, in the terms of the product.
type Delivery struct {
	Subscription string      // where the service reports from
	Resource     string      // what inside Subscription the occurrence concerns; empty when the service has no such level
	ID           string      // the id the service gives this occurrence
	Type         string      // the type id of the trigger it fires
	Data         node.Values // the values of the trigger's keys
}

// ErrIgnored is returned for a well-formed webhook that fires no trigger.
var ErrIgnored = errors.New("webhook fires no trigger")

// Receiver reads the webhooks of one service. body is the request body as
// received: the signature covers its bytes.
type Receiver interface {
	// Verify returns an error unless the service signed body. Nothing of the
	// request is trusted before it returns nil.
	Verify(header http.Header, body []byte) error
	// Parse reads a verified webhook. It returns ErrIgnored for one that fires
	// no trigger, and another error for one that cannot be read.
	Parse(header http.Header, body []byte) (Delivery, error)
}
