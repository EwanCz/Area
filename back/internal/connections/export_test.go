package connections

import "time"

// OpenTokens decrypts the tokens of c, read from the table.
func (k *Cipher) OpenTokens(c *Connection) error { return k.openTokens(c) }

// Budget is how long a whole refresh may last.
func (t *Tokens) Budget() time.Duration { return t.budget() }
