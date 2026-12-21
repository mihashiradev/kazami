package crypto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

type argonParams struct {
	memory  uint32 // KiB
	time    uint32
	threads uint8
}

var currentParams = argonParams{memory: 64 * 1024, time: 3, threads: 2}

const (
	saltSize = 16
	hashSize = 32

	// Limits for hashes read back from the database, so a damaged row cannot exhaust memory.
	maxArgonMemory = 1024 * 1024
	maxArgonTime   = 20
)

var errPasswordHash = errors.New("malformed password hash")

// Every hash needs 64 MiB, so parallel logins wait for a slot instead of exhausting memory.
var argonSlots = make(chan struct{}, max(2, min(4, runtime.NumCPU()/2)))

func argonKey(password string, salt []byte, p argonParams, size uint32) []byte {
	argonSlots <- struct{}{}
	defer func() { <-argonSlots }()
	return argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, size)
}

// HashPassword returns an argon2id hash in the PHC format.
func HashPassword(password string) string {
	salt := make([]byte, saltSize)
	_, _ = rand.Read(salt) // never fails
	return formatHash(currentParams, salt, argonKey(password, salt, currentParams, hashSize))
}

// VerifyPassword checks a password. outdated means the hash uses old parameters
// and should be replaced now, while the password is known.
func VerifyPassword(hash, password string) (ok, outdated bool, err error) {
	p, salt, want, err := parseHash(hash)
	if err != nil {
		return false, false, err
	}
	got := argonKey(password, salt, p, uint32(len(want))) //nolint:gosec // bounded by parseHash
	return subtle.ConstantTimeCompare(got, want) == 1, p != currentParams, nil
}

var dummyHash = sync.OnceValue(func() string { return HashPassword(NewToken("")) })

// VerifyNothing takes as long as VerifyPassword. It hides whether an account exists.
func VerifyNothing(password string) { _, _, _ = VerifyPassword(dummyHash(), password) }

func formatHash(p argonParams, salt, key []byte) string {
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memory, p.time, p.threads, b64(salt), b64(key))
}

func parseHash(s string) (p argonParams, salt, key []byte, err error) {
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return p, nil, nil, errPasswordHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return p, nil, nil, errPasswordHash
	}
	if p.memory == 0 || p.memory > maxArgonMemory || p.time == 0 || p.time > maxArgonTime || p.threads == 0 {
		return p, nil, nil, errPasswordHash
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	key, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(salt) < 8 || len(key) < 16 || len(key) > 64 {
		return p, nil, nil, errPasswordHash
	}
	return p, salt, key, nil
}
