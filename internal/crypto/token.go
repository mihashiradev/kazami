package crypto

import (
	"crypto/rand"
	"math/big"
	"strings"
)

// TokenKind is the readable start of a token.
type TokenKind string

// Token kinds.
const (
	TokenSession   TokenKind = "kz_ses_"
	TokenAPI       TokenKind = "kz_api_"
	TokenInvite    TokenKind = "kz_inv_"
	TokenReset     TokenKind = "kz_rst_"
	TokenChallenge TokenKind = "kz_mfa_"
	TokenSetup     TokenKind = "kz_set_"
	TokenFlow      TokenKind = "kz_sso_"
	TokenIngest    TokenKind = "kz_ing_"
)

const (
	base62       = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	tokenLength  = 32
	prefixLength = 11

	// No 0, O, 1, I or L: the code is read from a log and typed by hand.
	codeAlphabet  = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	setupCodeSize = 8

	recoveryAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
)

// NewToken returns a random token of about 190 bits.
func NewToken(kind TokenKind) string { return string(kind) + randomString(base62, tokenLength) }

// ValidToken reports whether a value has the form of a token of this kind.
func ValidToken(kind TokenKind, value string) bool {
	rest, ok := strings.CutPrefix(value, string(kind))
	return ok && len(rest) == tokenLength && strings.Trim(rest, base62) == ""
}

// TokenPrefix is the open part of a token, shown in lists.
func TokenPrefix(token string) string { return token[:min(len(token), prefixLength)] }

// NewSetupCode returns a code like "XXXX-XXXX".
func NewSetupCode() string {
	s := randomString(codeAlphabet, setupCodeSize)
	return s[:4] + "-" + s[4:]
}

// NewRecoveryCode returns a code like "xxxx-xxxx". It is stored as an HMAC and guessing is rate-limited.
func NewRecoveryCode() string {
	s := randomString(recoveryAlphabet, 8)
	return s[:4] + "-" + s[4:]
}

// NormalizeRecoveryCode forgives capitals, spaces and a missing hyphen.
func NormalizeRecoveryCode(code string) string { return grouped(strings.ToLower(code)) }

// NormalizeSetupCode forgives small letters, spaces and a missing hyphen.
func NormalizeSetupCode(code string) string { return grouped(strings.ToUpper(code)) }

func grouped(code string) string {
	code = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, code)
	if len(code) != 8 {
		return ""
	}
	return code[:4] + "-" + code[4:]
}

// HashToken returns the only form of a token that is stored.
func (k *Keys) HashToken(token string) []byte { return sum(k.tokens, token) }

// TokenHashes returns all hashes a token may be stored under: with the current
// key and with the keys used before rotations.
func (k *Keys) TokenHashes(token string) [][]byte {
	out := [][]byte{k.HashToken(token)}
	for _, key := range k.retired {
		out = append(out, sum(key, token))
	}
	return out
}

func randomString(alphabet string, n int) string {
	size := big.NewInt(int64(len(alphabet)))
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, size)
		if err != nil {
			panic(err) // crypto/rand never fails on supported systems
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}
