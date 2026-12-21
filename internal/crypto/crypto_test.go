package crypto

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func testKeys(t *testing.T, fill byte) *Keys {
	t.Helper()
	master := make([]byte, 32)
	for i := range master {
		master[i] = fill
	}
	k, err := Derive(master)
	require.NoError(t, err)
	return k
}

func TestDerive(t *testing.T) {
	a, again, b := testKeys(t, 1), testKeys(t, 1), testKeys(t, 2)

	require.Equal(t, a.ID(), again.ID())
	require.Equal(t, a.HashToken("x"), again.HashToken("x"))
	require.True(t, again.CheckMatches(a.CheckValue()))

	require.NotEqual(t, a.ID(), b.ID())
	require.NotEqual(t, a.HashToken("x"), b.HashToken("x"))
	require.False(t, b.CheckMatches(a.CheckValue()))
	require.False(t, b.CheckMatches(nil))

	require.Regexp(t, `^[0-9a-f]{4}·[0-9a-f]{4}·[0-9a-f]{4}$`, a.Fingerprint())
	// These values are stored in databases, so they must never change.
	require.Equal(t, "a7c1·c23d·dcc9", a.Fingerprint())

	_, err := Derive([]byte("short"))
	require.Error(t, err)
}

func TestSecret(t *testing.T) {
	k := testKeys(t, 1)
	aad := AAD("mail_settings", "password", "org1")
	s := k.Seal(aad, "s3cret")

	got, err := k.Open(aad, s)
	require.NoError(t, err)
	require.Equal(t, "s3cret", got)
	require.Equal(t, k.ID(), s.KeyID())
	require.NotEqual(t, s.blob, k.Seal(aad, "s3cret").blob, "a nonce must not repeat")

	// Another row, another key, damaged data.
	_, err = k.Open(AAD("mail_settings", "password", "org2"), s)
	require.ErrorIs(t, err, ErrSecret)
	_, err = testKeys(t, 2).Open(aad, s)
	require.ErrorIs(t, err, ErrSecret)
	for i := range s.blob {
		bad := Secret{blob: append([]byte(nil), s.blob...)}
		bad.blob[i] ^= 1
		_, err = k.Open(aad, bad)
		require.ErrorIs(t, err, ErrSecret, "byte %d", i)
	}
	for n := range s.blob {
		_, err = k.Open(aad, Secret{blob: s.blob[:n]})
		require.ErrorIs(t, err, ErrSecret)
	}
}

func TestSecretIsNeverPrinted(t *testing.T) {
	s := testKeys(t, 1).Seal("a", "s3cret")
	js, err := json.Marshal(map[string]any{"v": s, "p": &s})
	require.NoError(t, err)
	for _, out := range []string{fmt.Sprint(s), fmt.Sprintf("%v %+v %#v %s", s, s, s, &s), string(js), s.LogValue().String()} {
		require.Contains(t, out, "***")
		require.NotContains(t, out, fmt.Sprintf("%x", s.blob[5:9]))
	}
}

func TestSecretColumn(t *testing.T) {
	s := testKeys(t, 1).Seal("a", "v")
	v, err := s.Value()
	require.NoError(t, err)
	var back Secret
	require.NoError(t, back.Scan(v))
	require.Equal(t, s, back)
	require.NoError(t, back.Scan(nil))
	require.True(t, back.IsZero())
	v, err = back.Value()
	require.NoError(t, err)
	require.Nil(t, v)
	require.Error(t, back.Scan("text"))
}

func TestLast4(t *testing.T) {
	require.Equal(t, "wxyz", Last4("abcdefghijklmnopqrstuvwxyz"))
	require.Empty(t, Last4("hunter2"), "most of a short secret must not be shown")
}

func TestTokens(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		tok := NewToken(TokenAPI)
		require.Regexp(t, `^kz_api_[0-9A-Za-z]{32}$`, tok)
		require.Regexp(t, `^[A-HJKMNP-Z2-9]{4}-[A-HJKMNP-Z2-9]{4}$`, NewSetupCode())
		require.Regexp(t, `^[a-hjkmnp-z2-9]{4}-[a-hjkmnp-z2-9]{4}$`, NewRecoveryCode())
		require.False(t, seen[tok])
		seen[tok] = true
	}
	require.Equal(t, "kz_ing_7Hq2", TokenPrefix("kz_ing_7Hq2abcdef"))
	require.Equal(t, "kz", TokenPrefix("kz"))
}

func TestTokensSurviveRotation(t *testing.T) {
	before, after := testKeys(t, 1), testKeys(t, 2)
	stored := before.HashToken("kz_api_x")
	require.NotContains(t, after.TokenHashes("kz_api_x"), stored)
	after.Retire(before.TokenKey())
	require.Contains(t, after.TokenHashes("kz_api_x"), stored)
	require.Equal(t, after.HashToken("kz_api_x"), after.TokenHashes("kz_api_x")[0])
}

func TestCSRF(t *testing.T) {
	k := testKeys(t, 1)
	require.True(t, k.CSRFMatches("s1", k.CSRFToken("s1")))
	require.False(t, k.CSRFMatches("s2", k.CSRFToken("s1")))
	require.False(t, k.CSRFMatches("s1", ""))
}

func TestPassword(t *testing.T) {
	h := HashPassword("correct horse")
	require.True(t, strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$"), h)

	ok, outdated, err := VerifyPassword(h, "correct horse")
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, outdated)
	ok, _, err = VerifyPassword(h, "wrong")
	require.NoError(t, err)
	require.False(t, ok)

	// Made by the reference argon2 tool with weaker parameters.
	const old = "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	ok, outdated, err = VerifyPassword(old, "password")
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, outdated)
}

func TestPasswordHashIsValidated(t *testing.T) {
	good := HashPassword("x")
	for _, bad := range []string{
		"", "plain", strings.Replace(good, "argon2id", "argon2i", 1), strings.Replace(good, "v=19", "v=16", 1),
		strings.Replace(good, "m=65536", "m=4000000000", 1), strings.Replace(good, "t=3", "t=0", 1),
		strings.Replace(good, "p=2", "p=0", 1), good + "$", good[:len(good)-30],
	} {
		_, _, err := VerifyPassword(bad, "x")
		require.Error(t, err, bad)
	}
}

func TestTOTPVectors(t *testing.T) {
	// RFC 6238, appendix B, SHA1, the last six digits.
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	for at, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		got, err := TOTPCode(secret, time.Unix(at, 0))
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestVerifyTOTP(t *testing.T) {
	secret := NewTOTPSecret()
	require.Regexp(t, regexp.MustCompile(`^[A-Z2-7]{32}$`), secret)
	now := time.Unix(1_800_000_015, 0)
	code := func(offset time.Duration) string {
		c, err := TOTPCode(secret, now.Add(offset))
		require.NoError(t, err)
		return c
	}

	step, ok := VerifyTOTP(secret, code(0), now, 0)
	require.True(t, ok)
	_, ok = VerifyTOTP(secret, code(0), now, step)
	require.False(t, ok, "a code must work once")
	_, ok = VerifyTOTP(secret, code(-30*time.Second), now, step)
	require.False(t, ok, "an older code must not work after a newer one")
	_, ok = VerifyTOTP(secret, code(30*time.Second), now, step)
	require.True(t, ok)
	_, ok = VerifyTOTP(secret, code(-30*time.Second), now, 0)
	require.True(t, ok)
	_, ok = VerifyTOTP(secret, code(-90*time.Second), now, 0)
	require.False(t, ok)
	_, ok = VerifyTOTP(secret, "", now, 0)
	require.False(t, ok)
	_, ok = VerifyTOTP("not base32!", code(0), now, 0)
	require.False(t, ok)
}

func TestTOTPURI(t *testing.T) {
	require.Equal(t,
		"otpauth://totp/Kazami%20Hub:a@b.c?algorithm=SHA1&digits=6&issuer=Kazami%20Hub&period=30&secret=ABC",
		TOTPURI("ABC", "Kazami Hub", "a@b.c"))
}

func TestSign(t *testing.T) {
	a, err := Derive(bytes.Repeat([]byte{1}, 32))
	require.NoError(t, err)
	b, err := Derive(bytes.Repeat([]byte{2}, 32))
	require.NoError(t, err)
	v := a.Sign("sso", []byte("hello"))
	got, ok := a.Verify("sso", v)
	require.True(t, ok)
	require.Equal(t, "hello", string(got))
	_, ok = b.Verify("sso", v)
	require.False(t, ok, "another key")
	_, ok = a.Verify("link", v)
	require.False(t, ok, "another purpose")
	for _, bad := range []string{"", ".", v + "x", "x" + v, strings.TrimSuffix(v, v[len(v)-1:]), "aGVsbG8."} {
		_, ok = a.Verify("sso", bad)
		require.False(t, ok, bad)
	}
}
