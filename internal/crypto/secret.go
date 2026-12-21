package crypto

import (
	"crypto/rand"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
)

const (
	sealVersion = 1
	sealHeader  = 1 + 4 // version, key id
	hidden      = "***"
)

// ErrSecret means a sealed value cannot be opened: another key, another row or damaged data.
var ErrSecret = errors.New("cannot decrypt a stored secret")

// Secret is an encrypted value as stored in the database:
// version(1) | key_id(4) | nonce(12) | ciphertext+tag.
// It never prints its content.
type Secret struct{ blob []byte }

// AAD binds a sealed value to its place, so it cannot be moved to another row or column.
func AAD(table, column, id string) string { return table + "/" + column + "/" + id }

// Seal encrypts a value for the given place.
func (k *Keys) Seal(aad, plaintext string) Secret {
	out := make([]byte, sealHeader, sealHeader+k.secrets.NonceSize()+len(plaintext)+k.secrets.Overhead())
	out[0] = sealVersion
	binary.BigEndian.PutUint32(out[1:], uint32(k.id)) //nolint:gosec // the id is 4 bytes by construction
	nonce := make([]byte, k.secrets.NonceSize())
	_, _ = rand.Read(nonce) // never fails
	out = append(out, nonce...)
	return Secret{blob: k.secrets.Seal(out, nonce, []byte(plaintext), []byte(aad))}
}

// Open decrypts a value sealed for the given place.
func (k *Keys) Open(aad string, s Secret) (string, error) {
	body := sealHeader + k.secrets.NonceSize()
	if len(s.blob) < body || s.blob[0] != sealVersion || s.KeyID() != k.id {
		return "", ErrSecret
	}
	plain, err := k.secrets.Open(nil, s.blob[sealHeader:body], s.blob[body:], []byte(aad))
	if err != nil {
		return "", ErrSecret
	}
	return string(plain), nil
}

// IsZero reports whether there is no secret.
func (s Secret) IsZero() bool { return len(s.blob) == 0 }

// KeyID returns the id of the key that sealed the value.
func (s Secret) KeyID() KeyID {
	if len(s.blob) < sealHeader {
		return 0
	}
	return KeyID(binary.BigEndian.Uint32(s.blob[1:sealHeader]))
}

// Scan implements sql.Scanner.
func (s *Secret) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		s.blob = nil
	case []byte:
		s.blob = append([]byte(nil), v...)
	default:
		return fmt.Errorf("secret: unexpected type %T", src)
	}
	return nil
}

// Value implements driver.Valuer.
func (s Secret) Value() (driver.Value, error) {
	if s.IsZero() {
		return nil, nil
	}
	return s.blob, nil
}

func (s Secret) String() string { return hidden }

// GoString hides the value from the %#v verb.
func (s Secret) GoString() string { return hidden }

// LogValue hides the value from slog.
func (s Secret) LogValue() slog.Value { return slog.StringValue(hidden) }

// MarshalJSON hides the value from JSON.
func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + hidden + `"`), nil }

// Last4 returns the tail of a secret for display. Short secrets give nothing away.
func Last4(secret string) string {
	r := []rune(secret)
	if len(r) < 12 {
		return ""
	}
	return string(r[len(r)-4:])
}
