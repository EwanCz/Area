package connections

import "context"

// Revoker ends, at the provider of one service, the access a user granted.
type Revoker interface {
	// Revoke makes the provider refuse the tokens of c from now on. Its error
	// never holds a token, so it can be logged.
	Revoke(ctx context.Context, c Connection) error
}

// Discarder is a Revoker that can also free what a connection left at its
// provider after a new connection to the same service replaced it, without
// ending the grant of the new one. A revoker whose provider ends the whole
// grant of the user (Google's) does not implement it.
type Discarder interface {
	// Discard has the same guarantees as Revoke.
	Discard(ctx context.Context, c Connection) error
}
