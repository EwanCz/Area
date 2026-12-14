package connections

// OpenTokens decrypts the tokens of c, read from the table.
func (k *Cipher) OpenTokens(c *Connection) error { return k.openTokens(c) }
