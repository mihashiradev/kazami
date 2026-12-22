package webpush

import (
	"crypto/ecdh"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/require"
)

// The example of RFC 8291, appendix A.
func TestExample(t *testing.T) {
	raw, err := b64.DecodeString("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	require.NoError(t, err)
	own, err := ecdh.P256().NewPrivateKey(raw)
	require.NoError(t, err)
	salt, err := b64.DecodeString("DGv6ra1nlYgDCS1FRnbzlw")
	require.NoError(t, err)
	s := Subscription{
		Endpoint: "https://push.example.net/push/JzLQ3raZJfFBR0aqvOMsLrt54w4rJUsV",
		P256dh:   "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:     "BTBZMqHH6r4Tts7J_aSIgg",
	}
	require.NoError(t, s.Check())
	got, err := encrypt(s, []byte("When I grow up, I want to be a watermelon"), own, salt)
	require.NoError(t, err)
	header, body := got[:headerSize], got[headerSize:]
	require.Equal(t, "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8", b64.EncodeToString(header))
	require.Equal(t, "8pfeW0KbunFT06SuDKoJH9Ql87S1QUrdirN6GcG7sFz1y1sqLgVi1VhjVkHsUoEsbI_0LpXMuGvnzQ", b64.EncodeToString(body))

	full, err := Encrypt(s, []byte(strings.Repeat("x", MaxPayload)))
	require.NoError(t, err)
	require.Len(t, full, 4096)
	_, err = Encrypt(s, []byte(strings.Repeat("x", MaxPayload+1)))
	require.Error(t, err)

	for _, bad := range []Subscription{
		{Endpoint: "http://push.example.net/x", P256dh: s.P256dh, Auth: s.Auth}, {Endpoint: s.Endpoint, P256dh: "AAAA", Auth: s.Auth}, {Endpoint: s.Endpoint, P256dh: s.P256dh, Auth: "AAAA"},
	} {
		require.Error(t, bad.Check())
	}
}

func TestKey(t *testing.T) {
	k, err := NewKey()
	require.NoError(t, err)
	secret, err := k.Secret()
	require.NoError(t, err)
	same, err := ParseKey(secret)
	require.NoError(t, err)
	require.Equal(t, k.Public(), same.Public())

	now := time.Unix(1_800_000_000, 0)
	h, err := same.Authorization("https://fcm.googleapis.com/fcm/send/abc", "https://hub.example.com", now)
	require.NoError(t, err)
	token, ok := strings.CutPrefix(h, "vapid t=")
	require.True(t, ok)
	token, public, _ := strings.Cut(token, ", k=")
	require.Equal(t, k.Public(), public)
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.ES256})
	require.NoError(t, err)
	var claims struct {
		Aud string `json:"aud"`
		Sub string `json:"sub"`
		Exp int64  `json:"exp"`
	}
	require.NoError(t, parsed.Claims(&k.private.PublicKey, &claims))
	require.Equal(t, "https://fcm.googleapis.com", claims.Aud)
	require.Equal(t, "https://hub.example.com", claims.Sub)
	require.Equal(t, now.Add(12*time.Hour).Unix(), claims.Exp)
}
