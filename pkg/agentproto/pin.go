package agentproto

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strings"
)

// PinPrefix starts a pin, which looks like the one of curl --pinnedpubkey.
const PinPrefix = "sha256//"

// Pin identifies the public key of a hub that signs its certificate itself. key is in the PKIX form.
func Pin(key []byte) string {
	sum := sha256.Sum256(key)
	return PinPrefix + base64.StdEncoding.EncodeToString(sum[:])
}

// ValidPin reports whether a text looks like a pin.
func ValidPin(s string) bool {
	rest, ok := strings.CutPrefix(s, PinPrefix)
	raw, err := base64.StdEncoding.DecodeString(rest)
	return ok && err == nil && len(raw) == sha256.Size
}

// SamePin reports whether a public key has this pin.
func SamePin(pin string, key []byte) bool {
	return subtle.ConstantTimeCompare([]byte(pin), []byte(Pin(key))) == 1
}
