// Package config reads the hub configuration: two environment variables and
// command-line flags. Everything else lives in the database.
package config

import (
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"strings"
)

// Environment variable names. There are only two by design.
const (
	EnvSecretKey = "KAZAMI_SECRET_KEY" //nolint:gosec // a variable name, not a key
	EnvPublicURL = "KAZAMI_PUBLIC_URL"
)

const secretKeySize = 32

// SecretKey is the instance master key. It never prints its value.
type SecretKey struct{ b [secretKeySize]byte }

// Bytes returns a copy of the raw key.
func (k SecretKey) Bytes() []byte { return append([]byte(nil), k.b[:]...) }

// String hides the value from fmt.
func (k SecretKey) String() string { return "***" }

// GoString hides the value from the %#v verb.
func (k SecretKey) GoString() string { return "***" }

// LogValue hides the value from slog.
func (k SecretKey) LogValue() slog.Value { return slog.StringValue("***") }

// Config is everything the hub needs to start.
type Config struct {
	SecretKey SecretKey
	PublicURL *url.URL
	DataDir   string
	HTTPAddr  string
	LogLevel  slog.Level
}

// Load parses the flags of the serve command and the environment.
// It reports every environment problem at once rather than one per restart.
func Load(args []string, getenv func(string) string, usage io.Writer) (Config, error) {
	cfg := Config{LogLevel: slog.LevelInfo}

	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.StringVar(&cfg.DataDir, "data-dir", "/var/lib/kazami", "directory for all hub data")
	fs.StringVar(&cfg.HTTPAddr, "http-addr", ":8080", "address of the UI and API listener")
	fs.TextVar(&cfg.LogLevel, "log-level", slog.LevelInfo, "log level: debug, info, warn or error")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if cfg.DataDir == "" {
		return Config{}, errors.New("--data-dir must not be empty")
	}

	var keyErr, urlErr error
	cfg.SecretKey, keyErr = parseSecretKey(getenv(EnvSecretKey))
	cfg.PublicURL, urlErr = parsePublicURL(getenv(EnvPublicURL))
	if err := errors.Join(keyErr, urlErr); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// InsecureURL reports whether the public address has no TLS.
func (c Config) InsecureURL() bool { return c.PublicURL.Scheme == "http" }

func parseSecretKey(s string) (SecretKey, error) {
	const hint = "generate one with: openssl rand -base64 32"
	var key SecretKey

	s = strings.TrimSpace(s)
	if s == "" {
		return key, fmt.Errorf("%s is not set; %s", EnvSecretKey, hint)
	}
	// Accept both alphabets, with or without padding.
	std := strings.NewReplacer("-", "+", "_", "/").Replace(strings.TrimRight(s, "="))
	raw, err := base64.RawStdEncoding.DecodeString(std)
	if err != nil {
		// The decoder error is dropped on purpose: it may quote the key.
		return key, fmt.Errorf("%s is not valid base64; %s", EnvSecretKey, hint)
	}
	if len(raw) != secretKeySize {
		return key, fmt.Errorf("%s must decode to %d bytes, got %d; %s", EnvSecretKey, secretKeySize, len(raw), hint)
	}
	copy(key.b[:], raw)
	return key, nil
}

func parsePublicURL(s string) (*url.URL, error) {
	const example = "expected something like https://hub.example.com"

	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("%s is not set; %s", EnvPublicURL, example)
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("%s is not an absolute URL; %s", EnvPublicURL, example)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%s must not contain credentials; %s", EnvPublicURL, example)
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || strings.Contains(s, "#") {
		return nil, fmt.Errorf("%s must not contain a path, query or fragment; %s", EnvPublicURL, example)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !localHost(u.Hostname()) {
			return nil, fmt.Errorf("%s must use https; http is allowed only for localhost and *.local", EnvPublicURL)
		}
	default:
		return nil, fmt.Errorf("%s must use https; %s", EnvPublicURL, example)
	}
	return &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host)}, nil
}

func localHost(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
