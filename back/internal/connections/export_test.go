package connections

import "time"

// SetRefreshTimeout spares a test the real wait for a provider that hangs.
func (t *Tokens) SetRefreshTimeout(d time.Duration) { t.refreshTimeout = d }

// OpenTokens decrypts the tokens of c, read from the table.
func (k *Cipher) OpenTokens(c *Connection) error { return k.openTokens(c) }
