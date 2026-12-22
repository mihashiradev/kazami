// Package webpush makes messages for browsers and phones: Web Push (RFC 8030) with encryption
// (RFC 8291) and the signature of the sender, VAPID (RFC 8292).
package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	// MaxPayload is how much fits into one message: services take 4096 bytes together with the keys.
	MaxPayload = recordSize - headerSize - 1 - tagSize

	recordSize = 4096
	saltSize   = 16
	pointSize  = 65
	headerSize = saltSize + 4 + 1 + pointSize
	tagSize    = 16
	authSize   = 16
	keySize    = 16
	nonceSize  = 12

	tokenLife = 12 * time.Hour // at most 24 hours
)

var b64 = base64.RawURLEncoding

// Subscription is where a browser gets messages.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// Check reports what is wrong with a subscription.
func (s Subscription) Check() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("the endpoint is not an https address")
	}
	_, _, err = s.keys()
	return err
}

func (s Subscription) keys() (*ecdh.PublicKey, []byte, error) {
	raw, err := b64.DecodeString(s.P256dh)
	if err != nil {
		return nil, nil, fmt.Errorf("key of the browser: %w", err)
	}
	pub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("key of the browser: %w", err)
	}
	auth, err := b64.DecodeString(s.Auth)
	if err != nil || len(auth) != authSize {
		return nil, nil, errors.New("the secret of the browser is wrong")
	}
	return pub, auth, nil
}

// Encrypt makes the body of a request. Only the browser can read it.
func Encrypt(s Subscription, text []byte) ([]byte, error) {
	own, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, saltSize)
	_, _ = rand.Read(salt) // never fails
	return encrypt(s, text, own, salt)
}

func encrypt(s Subscription, text []byte, own *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(text) > MaxPayload {
		return nil, fmt.Errorf("the message has %d bytes, at most %d fit", len(text), MaxPayload)
	}
	theirs, auth, err := s.keys()
	if err != nil {
		return nil, err
	}
	shared, err := own.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	mine := own.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(theirs.Bytes())+string(mine), sha256.Size)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", keySize)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", nonceSize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, recordSize)
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, pointSize)
	out = append(out, mine...)
	last := append(append([]byte{}, text...), 2) // 2 marks the last record
	return aead.Seal(out, nonce, last, nil), nil
}

// Key signs the requests of the hub: a service takes messages for a subscription only from the key
// that the browser was shown.
type Key struct {
	private *ecdsa.PrivateKey
	public  string
}

// NewKey makes a key.
func NewKey() (Key, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Key{}, err
	}
	return keyOf(k)
}

// ParseKey reads a key written by String.
func ParseKey(text string) (Key, error) {
	raw, err := b64.DecodeString(text)
	if err != nil {
		return Key{}, err
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return Key{}, err
	}
	return keyOf(k)
}

func keyOf(k *ecdsa.PrivateKey) (Key, error) {
	pub, err := k.PublicKey.Bytes()
	return Key{private: k, public: b64.EncodeToString(pub)}, err
}

// Secret writes the private key.
func (k Key) Secret() (string, error) {
	raw, err := k.private.Bytes()
	return b64.EncodeToString(raw), err
}

// Public is what a browser needs to subscribe.
func (k Key) Public() string { return k.public }

// Authorization makes the header for a request to an endpoint. contact is an address of the sender,
// https: or mailto:, for the people who run the service.
func (k Key) Authorization(endpoint, contact string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: k.private}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return "", err
	}
	token, err := jwt.Signed(signer).Claims(map[string]any{
		"aud": u.Scheme + "://" + u.Host, "exp": now.Add(tokenLife).Unix(), "sub": contact,
	}).Serialize()
	return "vapid t=" + token + ", k=" + k.public, err
}
