package connections

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
)

// Cipher encrypts the tokens stored in the table connections, with
// AES-256-GCM.
type Cipher struct{ aead cipher.AEAD }

// NewCipher returns the Cipher of key, 32 bytes in base64. Its errors do not
// hold the key.
func NewCipher(key string) (*Cipher, error) {
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("TOKEN_ENCRYPTION_KEY must be 32 bytes in base64: generate one with `openssl rand -base64 32`")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

// The columns that hold a token or a webhook.
const (
	columnAccess  = "access_token"
	columnRefresh = "refresh_token"
	columnWebhook = "webhook"
)

// seal returns token encrypted for the column of the row of c.
func (k *Cipher) seal(c *Connection, column, token string) string {
	return base64.StdEncoding.EncodeToString(k.aead.Seal(nil, nil, []byte(token), place(c, column)))
}

// open returns the token seal encrypted. It fails with another key, and for a
// value changed or moved to another row or column.
func (k *Cipher) open(c *Connection, column, sealed string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", fmt.Errorf("the %s of %s is not encrypted", column, c.Service)
	}
	token, err := k.aead.Open(nil, nil, raw, place(c, column))
	if err != nil {
		return "", fmt.Errorf("the %s of %s cannot be decrypted with this TOKEN_ENCRYPTION_KEY", column, c.Service)
	}
	return string(token), nil
}

// place is authenticated with a token, so that a token copied to the row of
// another user cannot be used.
func place(c *Connection, column string) []byte {
	return []byte(c.UserID.String() + "/" + c.Service + "/" + column)
}

// sealTokens encrypts the tokens and the webhook of c.
func (k *Cipher) sealTokens(c *Connection) {
	c.AccessToken = k.seal(c, columnAccess, c.AccessToken)
	if c.RefreshToken != nil {
		sealed := k.seal(c, columnRefresh, *c.RefreshToken)
		c.RefreshToken = &sealed
	}
	if c.Webhook != nil {
		sealed := k.seal(c, columnWebhook, *c.Webhook)
		c.Webhook = &sealed
	}
}

// openTokens decrypts the tokens and the webhook of c.
func (k *Cipher) openTokens(c *Connection) error {
	access, err := k.open(c, columnAccess, c.AccessToken)
	if err != nil {
		return err
	}
	c.AccessToken = access
	if c.RefreshToken != nil {
		refresh, err := k.open(c, columnRefresh, *c.RefreshToken)
		if err != nil {
			return err
		}
		c.RefreshToken = &refresh
	}
	if c.Webhook != nil {
		webhook, err := k.open(c, columnWebhook, *c.Webhook)
		if err != nil {
			return err
		}
		c.Webhook = &webhook
	}
	return nil
}
