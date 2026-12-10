package users

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The argon2id parameters OWASP recommends as a minimum (Password Storage Cheat
// Sheet): 19 MiB of memory, 2 passes, 1 thread. Each hash takes that memory for
// its duration, so the sign-up rate limit of SEC-AUTH bounds the total.
const (
	argonMemoryKiB = 19 * 1024
	argonPasses    = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32
)

// HashPassword returns password hashed with argon2id and a random salt, as a
// PHC string: $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>, both in unpadded
// base64. The string carries the salt and the parameters, so a later check
// recomputes the hash the same way even after the parameters change.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("drawing a salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonPasses, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonPasses, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

var errMalformedHash = errors.New("the stored password hash is not an argon2id PHC string")

// VerifyPassword tells whether password is the one hashed into phc, a string
// HashPassword wrote. The parameters are read from phc, never from the
// constants, so a hash stored before they change still verifies.
func VerifyPassword(phc, password string) (bool, error) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" ||
		parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errMalformedHash
	}
	var memory, passes uint32
	var threads uint8
	_, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads)
	// Printed back, the parameters must give the same text, so nothing trails
	// them; argon2.IDKey panics on 0 passes or 0 threads.
	if err != nil || parts[3] != fmt.Sprintf("m=%d,t=%d,p=%d", memory, passes, threads) || passes == 0 || threads == 0 {
		return false, errMalformedHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errMalformedHash
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) != argonKeyLen {
		return false, errMalformedHash
	}
	got := argon2.IDKey([]byte(password), salt, passes, memory, threads, argonKeyLen)
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}
