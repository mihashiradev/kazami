package config

import (
	"bytes"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// 0xfb bytes encode to "+" and "/" in the standard alphabet, so both alphabets differ.
var rawKey = bytes.Repeat([]byte{0xfb, 0xff}, 16)

func env(key, url string) func(string) string {
	return func(name string) string {
		return map[string]string{EnvSecretKey: key, EnvPublicURL: url}[name]
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(Serve, nil, env(base64.StdEncoding.EncodeToString(rawKey), "https://Hub.Example.com/"), io.Discard, nil)
	require.NoError(t, err)
	require.Equal(t, "/var/lib/kazami", cfg.DataDir)
	require.Equal(t, ":8080", cfg.HTTPAddr)
	require.Equal(t, slog.LevelInfo, cfg.LogLevel.Level())
	require.Equal(t, "https://hub.example.com", cfg.PublicURL.String())
	require.Equal(t, rawKey, cfg.SecretKey.Bytes())
	require.False(t, cfg.InsecureURL())
}

func TestLoadFlags(t *testing.T) {
	good := env(base64.StdEncoding.EncodeToString(rawKey), "https://hub.example.com")

	cfg, err := Load(Serve, []string{"--data-dir=/tmp/k", "--http-addr", "127.0.0.1:9000", "--log-level=debug"}, good, io.Discard, nil)
	require.NoError(t, err)
	require.Equal(t, "/tmp/k", cfg.DataDir)
	require.Equal(t, "127.0.0.1:9000", cfg.HTTPAddr)
	require.Equal(t, slog.LevelDebug, cfg.LogLevel.Level())

	for _, args := range [][]string{{"--nope"}, {"--log-level=loud"}, {"extra"}, {"--data-dir="}} {
		_, err := Load(Serve, args, good, io.Discard, nil)
		require.Error(t, err, "%v", args)
	}
	_, err = Load(Serve, []string{"--help"}, good, io.Discard, nil)
	require.ErrorIs(t, err, flag.ErrHelp)
}

func TestAutocert(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(rawKey)
	cfg, err := Load(Serve, []string{"--tls-autocert"}, env(key, "https://hub.example.com"), io.Discard, nil)
	require.NoError(t, err)
	require.Equal(t, ":443", cfg.HTTPSAddr)
	require.Empty(t, cfg.TrustedProxies, "nobody stands in front of the hub")
	cfg, err = Load(Serve, []string{"--tls-autocert", "--trusted-proxies=10.0.0.0/8", "--deny-networks=192.168.0.0/16,fd00::/8"}, env(key, "https://hub.example.com"), io.Discard, nil)
	require.NoError(t, err)
	require.Equal(t, "10.0.0.0/8", cfg.TrustedProxies.String())
	require.Equal(t, "192.168.0.0/16,fd00::/8", cfg.DenyNetworks.String())
	for _, url := range []string{"https://hub.example.com:8443", "https://10.0.0.5", "https://hub", "http://localhost", "http://hub.local", "https://100.64.1.2", "https://[fd00::1]"} {
		_, err := Load(Serve, []string{"--tls-autocert"}, env(key, url), io.Discard, nil)
		require.ErrorContains(t, err, "--tls-autocert", url)
	}
	for _, url := range []string{"https://203.0.113.7", "https://[2001:db8::7]"} {
		_, err := Load(Serve, []string{"--tls-autocert"}, env(key, url), io.Discard, nil)
		require.NoError(t, err, url)
	}
	_, err = Load(Serve, []string{"--tls-autocert", "--http-addr="}, env(key, "https://hub.example.com"), io.Discard, nil)
	require.Error(t, err)
}

func TestSelfSigned(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(rawKey)
	for _, url := range []string{"https://192.168.1.5", "https://nas.local:8443", "https://hub"} {
		cfg, err := Load(Serve, []string{"--tls-self-signed", "--http-addr="}, env(key, url), io.Discard, nil)
		require.NoError(t, err, url)
		require.Empty(t, cfg.TrustedProxies)
	}
	_, err := Load(Serve, []string{"--tls-self-signed"}, env(key, "http://nas.local"), io.Discard, nil)
	require.ErrorContains(t, err, "https://")
	_, err = Load(Serve, []string{"--tls-self-signed", "--tls-autocert"}, env(key, "https://hub.example.com"), io.Discard, nil)
	require.ErrorContains(t, err, "exclude")
}

func TestLoadReportsAllEnvironmentProblems(t *testing.T) {
	_, err := Load(Serve, nil, env("", ""), io.Discard, nil)
	require.ErrorContains(t, err, EnvSecretKey)
	require.ErrorContains(t, err, EnvPublicURL)
	require.ErrorContains(t, err, "openssl rand -base64 32")
}

func TestParseSecretKey(t *testing.T) {
	for name, enc := range map[string]*base64.Encoding{
		"std": base64.StdEncoding, "raw std": base64.RawStdEncoding,
		"url": base64.URLEncoding, "raw url": base64.RawURLEncoding,
	} {
		t.Run(name, func(t *testing.T) {
			key, err := ParseSecretKey("key", " "+enc.EncodeToString(rawKey)+"\n")
			require.NoError(t, err)
			require.Equal(t, rawKey, key.Bytes())
		})
	}
	for name, s := range map[string]string{
		"garbage": "not base64!", "short": base64.StdEncoding.EncodeToString(rawKey[:31]),
		"long": base64.StdEncoding.EncodeToString(append([]byte{1}, rawKey...)),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseSecretKey("key", s)
			require.Error(t, err)
			require.NotContains(t, err.Error(), s, "the error must not leak the key")
		})
	}
}

func TestSecretKeyIsNeverPrinted(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString(rawKey)
	cfg, err := Load(Serve, nil, env(encoded, "https://hub.example.com"), io.Discard, nil)
	require.NoError(t, err)

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "key", cfg.SecretKey)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		fmt.Fprintf(&buf, verb, cfg.SecretKey)
		fmt.Fprintf(&buf, verb, cfg)
	}
	require.NotContains(t, buf.String(), encoded)
	require.NotContains(t, buf.String(), "251 255")
	require.NotContains(t, strings.ToLower(buf.String()), "0xfb")
}

func TestParsePublicURL(t *testing.T) {
	for _, s := range []string{
		"https://hub.example.com", "https://hub.example.com:8443", "https://10.0.0.5",
		"http://localhost:8080", "http://hub.local", "http://127.0.0.1:8080", "http://[::1]:8080",
	} {
		_, err := parsePublicURL(s)
		require.NoError(t, err, s)
	}
	for _, s := range []string{
		"hub.example.com", "/hub", "http://hub.example.com", "http://10.0.0.5", "http://notlocal",
		"ftp://hub.example.com", "https://hub.example.com/kazami", "https://hub.example.com?a=1",
		"https://hub.example.com?", "https://hub.example.com/#x", "https://user:pw@hub.example.com", "https://", "https://:8080",
	} {
		_, err := parsePublicURL(s)
		require.Error(t, err, s)
	}
}
