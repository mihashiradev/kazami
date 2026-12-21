package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // TOTP (RFC 6238) uses HMAC-SHA1, authenticator apps support nothing else reliably
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpPeriod = 30 // seconds
	totpDigits = 6
	totpSize   = 20 // bytes of a secret, 32 base32 characters
	totpWindow = 1  // steps of clock drift allowed in each direction
)

var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns a base32 secret for an authenticator app.
func NewTOTPSecret() string {
	b := make([]byte, totpSize)
	_, _ = rand.Read(b) // never fails
	return totpBase32.EncodeToString(b)
}

// TOTPURI returns the otpauth:// link that authenticator apps read from a QR code.
func TOTPURI(secret, issuer, account string) string {
	q := url.Values{"secret": {secret}, "issuer": {issuer}, "digits": {"6"}, "period": {"30"}, "algorithm": {"SHA1"}}
	// Some apps show "+" literally, so spaces must be %20.
	query := strings.ReplaceAll(q.Encode(), "+", "%20")
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(account) + "?" + query
}

// TOTPCode returns the code for a moment in time.
func TOTPCode(secret string, at time.Time) (string, error) {
	key, err := totpBase32.DecodeString(secret)
	if err != nil {
		return "", fmt.Errorf("totp secret: %w", err)
	}
	return totpAt(key, at.Unix()/totpPeriod), nil
}

// VerifyTOTP checks a code within one step of now. Codes at or before lastStep
// are refused, so a code works once. It returns the step to remember.
func VerifyTOTP(secret, code string, now time.Time, lastStep int64) (step int64, ok bool) {
	key, err := totpBase32.DecodeString(secret)
	if err != nil || len(code) != totpDigits {
		return 0, false
	}
	current := now.Unix() / totpPeriod
	for s := current - totpWindow; s <= current+totpWindow; s++ {
		if subtle.ConstantTimeCompare([]byte(totpAt(key, s)), []byte(code)) == 1 && s > lastStep {
			return s, true
		}
	}
	return 0, false
}

func totpAt(key []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) //nolint:gosec // time after 1970
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	h := m.Sum(nil)
	off := h[len(h)-1] & 0x0f
	n := binary.BigEndian.Uint32(h[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, n%1_000_000)
}
