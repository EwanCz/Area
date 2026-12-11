package connections

import "context"

// Revoker ends, at the provider of one service, the access a user granted.
type Revoker interface {
	// Revoke makes the provider refuse the tokens of c from now on. Its error
	// never holds a token, so it can be logged.
	Revoke(ctx context.Context, c Connection) error
}
