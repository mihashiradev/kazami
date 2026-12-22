// Package crypto holds every cryptographic primitive of the hub: keys derived
// from KAZAMI_SECRET_KEY, sealed secrets, tokens, passwords and one-time codes.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	hkdfSalt = "kazami/v1"

	infoSecrets = "kazami/v1/secrets" //nolint:gosec // a label, not a secret
	infoSession = "kazami/v1/session"
	infoTokens  = "kazami/v1/tokens" //nolint:gosec // a label, not a secret
	infoCheck   = "kazami/v1/check"
	infoBackup  = "kazami/v1/backup"

	keySize = 32
)

// KeyID tells which master key produced a value. It is public.
type KeyID int64

// Keys are independent keys derived from the master key.
type Keys struct {
	id      KeyID
	secrets cipher.AEAD
	session []byte
	tokens  []byte
	check   []byte
	backup  []byte
	// retired token keys, so tokens issued before a key rotation keep working.
	retired [][]byte
}

// Derive derives all keys from the 32-byte master key.
func Derive(master []byte) (*Keys, error) {
	if len(master) != keySize {
		return nil, fmt.Errorf("master key must be %d bytes, got %d", keySize, len(master))
	}
	out := map[string][]byte{infoSecrets: nil, infoSession: nil, infoTokens: nil, infoCheck: nil, infoBackup: nil}
	for info := range out {
		key, err := hkdf.Key(sha256.New, master, []byte(hkdfSalt), info, keySize)
		if err != nil {
			return nil, fmt.Errorf("derive %s: %w", info, err)
		}
		out[info] = key
	}
	block, err := aes.NewCipher(out[infoSecrets])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	k := &Keys{secrets: aead, session: out[infoSession], tokens: out[infoTokens], check: out[infoCheck], backup: out[infoBackup]}
	sum := sha256.Sum256(k.check)
	k.id = KeyID(binary.BigEndian.Uint32(sum[:4]))
	return k, nil
}

// ID identifies the master key.
func (k *Keys) ID() KeyID { return k.id }

// Fingerprint is a short public mark of the master key, like "9c1e·47af·d2b0".
func (k *Keys) Fingerprint() string {
	sum := sha256.Sum256(k.check)
	h := hex.EncodeToString(sum[:6])
	return h[:4] + "·" + h[4:8] + "·" + h[8:]
}

// CheckValue is stored in the database to notice a wrong master key at start.
func (k *Keys) CheckValue() []byte { return sum(k.check, "kazami") }

// CheckMatches compares a stored check value with this key.
func (k *Keys) CheckMatches(stored []byte) bool { return hmac.Equal(stored, k.CheckValue()) }

// CSRFToken returns the value a browser must send along with its session cookie.
func (k *Keys) CSRFToken(sessionID string) string {
	return base64.RawURLEncoding.EncodeToString(sum(k.session, "csrf/"+sessionID))
}

// CSRFMatches checks a value received from a browser.
func (k *Keys) CSRFMatches(sessionID, token string) bool {
	return hmac.Equal([]byte(token), []byte(k.CSRFToken(sessionID)))
}

// Sign makes a value that a browser keeps for the hub and cannot change. A value signed for
// one purpose is not accepted for another. The contents are readable.
func (k *Keys) Sign(purpose string, payload []byte) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(sum(k.session, purpose+"/"+string(payload)))
}

// Verify returns the payload of a value made by Sign.
func (k *Keys) Verify(purpose, value string) ([]byte, bool) {
	body, mac, _ := strings.Cut(value, ".")
	payload, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return nil, false
	}
	got, err := base64.RawURLEncoding.DecodeString(mac)
	return payload, err == nil && hmac.Equal(got, sum(k.session, purpose+"/"+string(payload)))
}

// Pseudonym makes a short name of a value. The same value has the same name, and nobody without the
// key can find the value by trying all of them.
func (k *Keys) Pseudonym(purpose, value string) string {
	return hex.EncodeToString(sum(k.session, purpose+"/"+value)[:4])
}

// TokenKey exposes the token key only to store it, sealed, during a key rotation.
func (k *Keys) TokenKey() []byte { return append([]byte(nil), k.tokens...) }

// Retire adds a token key from before a rotation.
func (k *Keys) Retire(tokenKey []byte) { k.retired = append(k.retired, tokenKey) }

func sum(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}
