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
	"net/netip"
	"net/url"
	"strings"

	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/platform/memlimit"
)

// Environment variable names. There are only two by design.
const (
	EnvSecretKey = "KAZAMI_SECRET_KEY" //nolint:gosec // a variable name, not a key
	EnvPublicURL = "KAZAMI_PUBLIC_URL"
	// EnvAgentToken is a key made before the setup, for an agent that is installed together with the hub.
	EnvAgentToken = "KAZAMI_AGENT_TOKEN" //nolint:gosec // a variable name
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
	// LogLevel can be changed while the hub runs.
	LogLevel *slog.LevelVar
	// TrustedProxies are the networks whose X-Forwarded-For header is believed.
	TrustedProxies Networks
	// DenyNetworks are the networks that the hub never connects to, whatever people write in settings.
	DenyNetworks Networks
	// Addresses for programs that send data and for a Prometheus that watches the hub. Empty means off.
	OTLPGRPCAddr, OTLPHTTPAddr, MetricsAddr, SyslogAddr string
	MemoryLimit                                         memlimit.Limit
	// AgentImage is the container image that the UI offers for agents, empty for the default one.
	AgentImage string
	// NoUpdateCheck forbids asking about new versions.
	NoUpdateCheck bool
	// Autocert makes the hub get its own certificate; the UI is then on HTTPSAddr.
	Autocert   bool
	AgentToken string
	// SelfSigned does the same with a certificate that the hub signs itself.
	SelfSigned               bool
	HTTPSAddr, ACMEDirectory string
}

// Networks is a comma-separated list of networks for a flag.
type Networks []netip.Prefix

// String implements flag.Value.
func (n Networks) String() string {
	parts := make([]string, len(n))
	for i, p := range n {
		parts[i] = p.String()
	}
	return strings.Join(parts, ",")
}

// Set implements flag.Value. An empty text means that there are none.
func (n *Networks) Set(s string) error {
	*n = nil
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			return fmt.Errorf("%q is not a network like 10.0.0.0/8", part)
		}
		*n = append(*n, p.Masked())
	}
	return nil
}

// A proxy usually runs next to the hub: on the same machine or in the same private network.
func privateNetworks() Networks {
	var n Networks
	if err := n.Set("127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"); err != nil {
		panic(err)
	}
	return n
}

// Serve is the command that runs the hub.
const Serve = "serve"

// Load parses the flags of a command and the environment. extra adds flags that only this
// command has. It reports every environment problem at once rather than one per restart.
func Load(command string, args []string, getenv func(string) string, usage io.Writer, extra func(*flag.FlagSet)) (Config, error) {
	cfg := Config{LogLevel: new(slog.LevelVar), TrustedProxies: privateNetworks()}

	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.StringVar(&cfg.DataDir, "data-dir", "/var/lib/kazami", "directory for all hub data")
	if command == Serve {
		fs.StringVar(&cfg.HTTPAddr, "http-addr", ":8080", "address of the UI and API listener")
		fs.BoolVar(&cfg.Autocert, "tls-autocert", false, "get a certificate from Let's Encrypt for the domain or the address of the hub and accept its terms; for a hub without a reverse proxy, ports 80 and 443 must lead to --http-addr and --https-addr")
		fs.BoolVar(&cfg.SelfSigned, "tls-self-signed", false, "use a certificate that the hub signs itself, for a private network; browsers warn about it")
		fs.StringVar(&cfg.HTTPSAddr, "https-addr", ":443", "address of the UI and API with --tls-autocert or --tls-self-signed; --http-addr then only redirects to it")
		fs.StringVar(&cfg.ACMEDirectory, "acme-directory", "", "another certificate authority with the ACME protocol for --tls-autocert")
		fs.StringVar(&cfg.OTLPGRPCAddr, "otlp-grpc-addr", ":4317", "address of the OTLP/gRPC listener, empty to turn it off")
		fs.StringVar(&cfg.OTLPHTTPAddr, "otlp-http-addr", ":4318", "address of the OTLP/HTTP listener, empty to turn it off")
		fs.StringVar(&cfg.SyslogAddr, "syslog-addr", ":514", "address of syslog over UDP and TCP, empty to turn it off")
		fs.StringVar(&cfg.MetricsAddr, "metrics-addr", "", "address of /metrics about the hub itself, off by default; it has no authentication")
		fs.StringVar(&cfg.AgentImage, "agent-image", "", "container image of the agent in the commands of the UI, by default the one of the same version")
		cfg.MemoryLimit = memlimit.Limit{Percent: 80}
		fs.Var(&cfg.MemoryLimit, "memory-limit", "memory the hub may use: a share like 80%, a size like 2GiB, or 0 for no limit")
		fs.TextVar(cfg.LogLevel, "log-level", new(slog.LevelVar), "log level: debug, info, warn or error")
		fs.BoolVar(&cfg.NoUpdateCheck, "no-update-check", false, "never ask GitHub about new versions of Kazami")
		fs.Var(&cfg.TrustedProxies, "trusted-proxies", "networks of reverse proxies whose X-Forwarded-For is believed; none with --tls-autocert and --tls-self-signed")
		fs.Var(&cfg.DenyNetworks, "deny-networks", "networks that the hub must not connect to for webhooks, targets, mail and so on, in addition to link-local addresses")
	}
	if extra != nil {
		extra(fs)
	}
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
	cfg.SecretKey, keyErr = ParseSecretKey(EnvSecretKey, getenv(EnvSecretKey))
	cfg.PublicURL, urlErr = parsePublicURL(getenv(EnvPublicURL))
	if err := errors.Join(keyErr, urlErr); err != nil {
		return Config{}, err
	}
	if cfg.AgentToken = getenv(EnvAgentToken); cfg.AgentToken != "" && !crypto.ValidToken(crypto.TokenIngest, cfg.AgentToken) {
		return Config{}, fmt.Errorf("%s must be %s and 32 Latin letters and digits", EnvAgentToken, crypto.TokenIngest)
	}
	if cfg.OwnTLS() {
		// There is no proxy, so everybody who writes this header lies.
		chosen := false
		fs.Visit(func(f *flag.Flag) { chosen = chosen || f.Name == "trusted-proxies" })
		if !chosen {
			cfg.TrustedProxies = nil
		}
		if err := cfg.checkTLS(); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

// OwnTLS reports whether people connect to the hub itself and not to a reverse proxy.
func (c Config) OwnTLS() bool { return c.Autocert || c.SelfSigned }

func (c Config) checkTLS() error {
	host := c.PublicURL.Hostname()
	switch {
	case c.Autocert && c.SelfSigned:
		return errors.New("--tls-autocert and --tls-self-signed exclude each other")
	case c.PublicURL.Scheme != "https":
		return fmt.Errorf("--tls-autocert and --tls-self-signed need %s that starts with https://", EnvPublicURL)
	case c.HTTPSAddr == "":
		return errors.New("a hub with its own certificate needs --https-addr")
	case c.SelfSigned:
		return nil
	case c.HTTPAddr == "":
		return errors.New("--tls-autocert needs both --http-addr and --https-addr")
	}
	// A public authority gives certificates only to what is seen from the internet, and checks it
	// on the standard ports.
	ip, err := netip.ParseAddr(host)
	if c.PublicURL.Port() != "" || err == nil && !publicIP(ip) || err != nil && !strings.Contains(host, ".") {
		return fmt.Errorf("--tls-autocert needs %s like https://hub.example.com or https://203.0.113.7: a domain or an address of the internet, without a port. In a private network use --tls-self-signed", EnvPublicURL)
	}
	return nil
}

var sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedNetwork.Contains(ip)
}

// InsecureURL reports whether the public address has no TLS.
func (c Config) InsecureURL() bool { return c.PublicURL.Scheme == "http" }

// ParseSecretKey reads a master key. name says in errors where it came from.
func ParseSecretKey(name, s string) (SecretKey, error) {
	const hint = "generate one with: openssl rand -base64 32"
	var key SecretKey

	s = strings.TrimSpace(s)
	if s == "" {
		return key, fmt.Errorf("%s is not set; %s", name, hint)
	}
	// Accept both alphabets, with or without padding.
	std := strings.NewReplacer("-", "+", "_", "/").Replace(strings.TrimRight(s, "="))
	raw, err := base64.RawStdEncoding.DecodeString(std)
	if err != nil {
		// The decoder error is dropped on purpose: it may quote the key.
		return key, fmt.Errorf("%s is not valid base64; %s", name, hint)
	}
	if len(raw) != secretKeySize {
		return key, fmt.Errorf("%s must decode to %d bytes, got %d; %s", name, secretKeySize, len(raw), hint)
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
