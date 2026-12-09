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

func TestVerifyPasswordAcceptsOnlyThePasswordHashed(t *testing.T) {
	t.Parallel()
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		password string
		want     bool
	}{
		{"correct horse", true},
		{"correct horse ", false},
		{"Correct horse", false},
		{"", false},
	} {
		got, err := VerifyPassword(hash, tt.password)
		if err != nil || got != tt.want {
			t.Errorf("VerifyPassword(hash, %q) = %v, %v; want %v, nil", tt.password, got, err, tt.want)
		}
	}
}

// A hash stored with other parameters than today's must still verify: the
// parameters are read from the string.
func TestVerifyPasswordReadsTheParametersFromTheHash(t *testing.T) {
	t.Parallel()
	salt := []byte("sixteen byte salt")
	key := argon2.IDKey([]byte("correct horse"), salt, 1, 8*1024, 2, 32)
	hash := "$argon2id$v=19$m=8192,t=1,p=2$" + base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(key)

	if ok, err := VerifyPassword(hash, "correct horse"); !ok || err != nil {
		t.Errorf("VerifyPassword() = %v, %v; want true, nil", ok, err)
	}
}

func TestVerifyPasswordRefusesAMalformedHash(t *testing.T) {
	t.Parallel()
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(hash, "$") // "", argon2id, v=19, m=…,t=…,p=…, salt, key
	with := func(i int, v string) string {
		p := append([]string(nil), parts...)
		p[i] = v
		return strings.Join(p, "$")
	}
	for name, bad := range map[string]string{
		"empty":                  "",
		"bcrypt":                 "$2a$10$abcdefghijklmnopqrstuuabcdefghijklmnopqrstuvwxyz01234",
		"argon2i":                with(1, "argon2i"),
		"another version":        with(2, "v=16"),
		"zero passes":            with(3, "m=19456,t=0,p=1"),
		"zero threads":           with(3, "m=19456,t=2,p=0"),
		"text after the threads": with(3, "m=19456,t=2,p=1x"),
		"salt not base64":        with(4, "not base64!"),
		"empty salt":             with(4, ""),
		"key of another length":  with(5, base64.RawStdEncoding.EncodeToString([]byte("short"))),
		"one part too many":      hash + "$",
	} {
		if ok, err := VerifyPassword(bad, "correct horse"); ok || err == nil {
			t.Errorf("%s: VerifyPassword(%q) = %v, %v; want false and an error", name, bad, ok, err)
		}
	}
}
