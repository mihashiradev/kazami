package ai

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/redact"
	"github.com/mihashiradev/kazami/internal/service/hosts"
)

func TestMaskSecrets(t *testing.T) {
	for text, want := range map[string]string{
		"connect postgres://app:hunter2@db:5432/shop failed":                             "connect postgres://app:***@db:5432/shop failed",
		"DB_PASSWORD=hunter2 REDIS_HOST=cache":                                           "DB_PASSWORD=*** REDIS_HOST=cache",
		`{"user":"ann","password":"hunter22","age":3}`:                                   `{"user":"ann","password":"***","age":3}`,
		"api_key: 'abcdef123456'":                                                        "api_key: '***'",
		"Authorization: Bearer abcdefghijklmnop":                                         "Authorization: Bearer ***",
		"curl -H 'authorization: Basic YWxhZGRpbg=='":                                    "curl -H 'authorization: Basic ***'",
		"key sk-ant-" + strings.Repeat("a1", 12) + " used":                               "key *** used",
		"kz_agent_abcdefgh12345678 is revoked":                                           "*** is revoked",
		"AKIAIOSFODNN7EXAMPLE":                                                           "***",
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789 pushed":                                "*** pushed",
		"token=eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0.c2lnbmF0dXJl":                       "token=***",
		"-----BEGIN RSA PRIVATE KEY-----\nabc\ndef\n-----END RSA PRIVATE KEY-----\nnext": "***\nnext",
		// Ordinary lines stay.
		"token expired":                           "token expired",
		"invalid password for user ann":           "invalid password for user ann",
		"max_tokens=100 out of memory, exit 137":  "max_tokens=100 out of memory, exit 137",
		"GET http://api:8080/users/7 200 in 14ms": "GET http://api:8080/users/7 200 in 14ms",
		"tokens: 5": "tokens: 5",
	} {
		require.Equal(t, want, redact.Secrets(text), text)
	}
}

// A model outside of the hub asks many times, and nothing is remembered between the answers.
func TestLastingNames(t *testing.T) {
	names := func(texts ...string) (out []string) {
		k := newMasker(true, true, []hosts.Host{{Name: "web-01", IPs: []string{"10.0.0.1"}}})
		k.code = func(a netip.Addr) string { return strings.ReplaceAll(a.String(), ".", "x") }
		for _, text := range texts {
			out = append(out, k.hide(text))
		}
		return out
	}
	require.Equal(t, []string{"from addr-10x0x0x9 to addr-web-01"}, names("from 10.0.0.9 to 10.0.0.1"))
	require.Equal(t, []string{"addr-10x0x0x8", "addr-10x0x0x9:80"}, names("10.0.0.8", "10.0.0.9:80"))
}

func TestAddresses(t *testing.T) {
	k := newMasker(true, true, []hosts.Host{{Name: "web-01", IPs: []string{"10.0.0.5", "fd00::5"}}})
	hide := func(text, want string) {
		t.Helper()
		got := k.hide(text)
		require.Equal(t, want, got)
		require.Equal(t, text, k.show(got), "the person sees what was there")
	}
	hide("from 10.0.0.5:443 to 203.0.113.9.", "from addr-web-01:443 to addr-1.")
	hide("again 203.0.113.9, new 203.0.113.10", "again addr-1, new addr-2")
	hide("[fd00::5]:80 and 2001:db8::1", "[addr-web-01.2]:80 and addr-3")
	hide("10.0.0.0/8 is a network", "addr-4/8 is a network")
	hide(`instance="10.0.0.5:9100"`, `instance="addr-web-01:9100"`)
	for _, same := range []string{"127.0.0.1:80 and ::1", "at 14:05:33 v1.27.5 nginx:1.25", "std::string foo::bar", "2026-12-22 14:05:01.123", "app.example.com:80", "0.0.0.0:80"} {
		require.Equal(t, same, k.hide(same))
	}
	require.Equal(t, "addr-99 is not known", k.show("addr-99 is not known"))
	require.Equal(t, "10.0.0.5", newMasker(true, false, nil).hide("10.0.0.5"))
	require.Equal(t, "password=x1y2z3", newMasker(false, false, nil).hide("password=x1y2z3"))
}
