package users

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

// The parameters OWASP recommends for argon2id, written here from the
// cheat sheet rather than read from the constants under test.
const owaspPrefix = "$argon2id$v=19$m=19456,t=2,p=1$"

func TestHashPasswordIsArgon2idOfThePasswordWithOWASPParameters(t *testing.T) {
	t.Parallel()
	password := "correct horse"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	rest, ok := strings.CutPrefix(hash, owaspPrefix)
	if !ok {
		t.Fatalf("hash = %q, want the prefix %q", hash, owaspPrefix)
	}
	saltB64, keyB64, ok := strings.Cut(rest, "$")
	if !ok {
		t.Fatalf("hash = %q, want <salt>$<key> after the parameters", hash)
	}
	salt, err := base64.RawStdEncoding.DecodeString(saltB64)
	if err != nil || len(salt) != 16 {
		t.Fatalf("salt %q: %d bytes, err %v; want 16 bytes", saltB64, len(salt), err)
	}
	key, err := base64.RawStdEncoding.DecodeString(keyB64)
	if err != nil {
		t.Fatal(err)
	}
	// Recomputed with the parameters of the prefix: the stored key is the one a
	// login will recompute from the password.
	if want := argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32); !bytes.Equal(key, want) {
		t.Errorf("key = %x, want argon2id of the password: %x", key, want)
	}
	if strings.Contains(hash, password) {
		t.Errorf("hash %q holds the password", hash)
	}
}

func TestHashPasswordSaltsEachHash(t *testing.T) {
	t.Parallel()
	a, err := HashPassword("same password")
	if err != nil {
		t.Fatal(err)
	}
	b, err := HashPassword("same password")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Errorf("two hashes of the same password are equal: %q", a)
	}
}
