// Package config reads the settings of the agent from the environment. Everything else comes
// from the hub.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/agent/watch"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Config is how the agent was started.
type Config struct {
	Hub      *url.URL
	Token    string
	Hostname string // empty means the name of the machine
	Project  string
	Tags     []string

	// Replay is for how long accepted data is kept, to repeat it if the hub crashes.
	Replay      time.Duration
	BufferBytes int64
	Insecure    bool
	CAFile      string
	// Pin is the key of a hub that signs its certificate itself.
	Pin string
	// Connect is where to connect instead of the address of the hub, for an agent next to it.
	Connect      string
	LogLevel     slog.Level
	DockerSocket string
	// HostRoot is where the root of the machine is mounted.
	HostRoot string
	StateDir string
	// SMART turns on questions to disks about their health. They need privileges.
	SMART bool
	// Scrape lets the agent read programs of the machine for the hub, and Allow also those of these
	// networks.
	Scrape bool
	Allow  []netip.Prefix
	// Checks lets the agent ask sites and other addresses for the hub whether they answer: those of the
	// machine and its networks, of the internet, and of these private networks.
	Checks     bool
	ChecksNets []netip.Prefix
	// Exporters are the programs that read databases, by the type of a database. A program that is not
	// there is left out.
	Exporters map[string]string
	// LogFolders are the folders of the machine whose files the hub may read as logs, none if its owner
	// has forbidden it.
	LogFolders []string
	// Processes is what is collected about processes: agentproto.ProcessesOn, ProcessesArgs or ProcessesOff.
	Processes string
	// Actions lets people start and stop containers from the hub.
	Actions bool
	// Watch tells people if the hub itself is down.
	Watch watch.Config
	// Kubernetes is what the agent watches in a cluster: KubernetesNode, KubernetesCluster or nothing.
	Kubernetes string
	// Node is the name of the node, and Cluster is how its owner calls the cluster.
	Node, Cluster string
}

// Parts of an agent in Kubernetes.
const (
	KubernetesNode    = "node"
	KubernetesCluster = "cluster"
)

const (
	maxBufferMB = 1 << 20
	exporters   = "/usr/local/lib/kazami-agent" // where the image and the archive of a release have them
	maxSecret   = 4 << 10

	minWatch, maxWatch = time.Minute, 24 * time.Hour
)

var (
	reBot  = regexp.MustCompile(`^\d{3,20}:[A-Za-z0-9_-]{20,100}$`)
	reChat = regexp.MustCompile(`^(@[A-Za-z][A-Za-z0-9_]{3,63}|-?\d{1,20})$`)
)

// Load reads the environment and reports all problems at once.
func Load(getenv func(string) string) (Config, error) {
	var errs []error
	bad := func(name, format string, args ...any) {
		errs = append(errs, fmt.Errorf("KAZAMI_%s "+format, append([]any{name}, args...)...))
	}
	get := func(name, def string) string {
		if v := strings.TrimSpace(getenv("KAZAMI_" + name)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		Token: get("TOKEN", ""), Hostname: get("HOSTNAME", ""), Project: get("PROJECT", ""), CAFile: get("CA_FILE", ""),
		Pin: get("HUB_PIN", ""), Connect: get("HUB_CONNECT", ""),
		DockerSocket: get("DOCKER_SOCKET", "/var/run/docker.sock"), HostRoot: get("HOST_ROOT", defaultRoot()), StateDir: get("STATE_DIR", "/var/lib/kazami-agent"),
	}
	var err error
	raw := get("HUB", "")
	c.Hub, err = url.Parse(strings.TrimRight(raw, "/"))
	switch {
	case raw == "":
		bad("HUB", "is not set: it is the address of the hub, for example https://kazami.example.com")
	case err != nil || c.Hub.Scheme != "https" && c.Hub.Scheme != "http" || c.Hub.Host == "" || c.Hub.RawQuery != "" || c.Hub.User != nil:
		bad("HUB", "must be an address like https://kazami.example.com")
	}
	switch {
	case c.Token == "":
		bad("TOKEN", "is not set: get a key in Kazami → Hosts → Add host")
	case !strings.HasPrefix(c.Token, string(crypto.TokenIngest)):
		bad("TOKEN", "must start with %s", crypto.TokenIngest)
	}
	if c.Pin != "" && !agentproto.ValidPin(c.Pin) {
		bad("HUB_PIN", "must look like %s…, copy it from Kazami → Hosts → Add host", agentproto.PinPrefix)
	}
	if c.Connect != "" {
		if _, _, err := net.SplitHostPort(c.Connect); err != nil {
			bad("HUB_CONNECT", "must be an address like 127.0.0.1:443")
		}
	}
	for tag := range strings.SplitSeq(get("TAGS", ""), ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			c.Tags = append(c.Tags, tag)
		}
	}
	replay := get("REPLAY_WINDOW", "30s")
	if replay != "0" {
		if c.Replay, err = time.ParseDuration(replay); err != nil || c.Replay < 0 || c.Replay > 10*time.Minute {
			bad("REPLAY_WINDOW", "must be a time from 0 to 10m, for example 30s")
		}
	}
	mb, err := strconv.ParseInt(get("BUFFER_MB", "256"), 10, 64)
	if err != nil || mb < 1 || mb > maxBufferMB {
		bad("BUFFER_MB", "must be a number of megabytes from 1")
	}
	c.BufferBytes = mb << 20
	if c.Insecure, err = strconv.ParseBool(get("INSECURE_SKIP_VERIFY", "false")); err != nil {
		bad("INSECURE_SKIP_VERIFY", "must be true or false")
	}
	if c.SMART, err = strconv.ParseBool(get("SMART", "false")); err != nil {
		bad("SMART", "must be true or false")
	}
	if c.Actions, err = strconv.ParseBool(get("ACTIONS", "false")); err != nil {
		bad("ACTIONS", "must be true or false")
	}
	switch c.Processes = strings.ToLower(get("PROCESSES", agentproto.ProcessesOn)); c.Processes {
	case agentproto.ProcessesOn, agentproto.ProcessesArgs, agentproto.ProcessesOff:
	default:
		bad("PROCESSES", "must be on, args or off")
	}
	c.Node, c.Cluster = get("NODE_NAME", ""), get("CLUSTER", "")
	switch c.Kubernetes = strings.ToLower(get("KUBERNETES", "")); c.Kubernetes {
	case "":
	case KubernetesNode:
		if c.Node == "" {
			bad("NODE_NAME", "is not set: take it from spec.nodeName, as the manifest of Kazami does")
		}
		if c.Hostname == "" {
			c.Hostname = c.Node
		}
		c.Actions = false // the cluster decides what works
	case KubernetesCluster:
	default:
		bad("KUBERNETES", "must be node or cluster")
	}
	c.Exporters = map[string]string{}
	for kind, file := range map[string]string{agentproto.TypePostgres: "postgres_exporter", agentproto.TypeMySQL: "mysqld_exporter", agentproto.TypeRedis: "redis_exporter"} {
		name := "EXPORTER_" + strings.ToUpper(kind)
		path := get(name, "")
		if own := path != ""; !own {
			path = filepath.Join(exporters, file)
		} else if !filepath.IsAbs(path) {
			bad(name, "must be a full path of a program")
		} else if _, err := os.Stat(path); err != nil {
			bad(name, "is a program that is not there: %s", path)
		}
		if _, err := os.Stat(path); err == nil {
			c.Exporters[kind] = path
		}
	}
	networks := func(name string) (on bool, list []netip.Prefix) {
		on = true
		for one := range strings.SplitSeq(get(name, ""), ",") {
			switch one = strings.TrimSpace(one); strings.ToLower(one) {
			case "":
			case "off":
				on = false
			default:
				p, err := network(one)
				if err != nil {
					bad(name, "must be networks or addresses like 10.0.5.0/24,10.0.6.7, or off")
				}
				list = append(list, p)
			}
		}
		return on, list
	}
	c.Scrape, c.Allow = networks("SCRAPE_ALLOW")
	c.Checks, c.ChecksNets = networks("CHECKS_ALLOW")
	c.LogFolders = []string{agentproto.LogFolder}
	for one := range strings.SplitSeq(get("LOGS_ALLOW", ""), ",") {
		switch one = strings.TrimSpace(one); {
		case one == "":
		case strings.EqualFold(one, "off"):
			c.LogFolders = nil
		case !path.IsAbs(one) || path.Clean(one) == "/":
			bad("LOGS_ALLOW", "must be folders like /srv/shop/logs,/opt/app/log, or off")
		case c.LogFolders != nil && !slices.Contains(c.LogFolders, path.Clean(one)):
			c.LogFolders = append(c.LogFolders, path.Clean(one))
		}
	}
	c.Watch = watch.Config{
		TelegramToken: get("WATCH_TELEGRAM_TOKEN", ""), TelegramChat: get("WATCH_TELEGRAM_CHAT", ""), Webhook: get("WATCH_WEBHOOK", ""),
		Lang: strings.ToLower(get("WATCH_LANG", "en")),
	}
	// Tokens are secrets, so errors do not repeat them.
	if c.Watch.TelegramToken != "" && !reBot.MatchString(c.Watch.TelegramToken) {
		bad("WATCH_TELEGRAM_TOKEN", "must be the token of a bot from @BotFather")
	}
	switch chat := c.Watch.TelegramChat; {
	case (chat == "") != (c.Watch.TelegramToken == ""):
		bad("WATCH_TELEGRAM_CHAT", "and KAZAMI_WATCH_TELEGRAM_TOKEN work only together")
	case chat != "" && !reChat.MatchString(chat):
		bad("WATCH_TELEGRAM_CHAT", "must be the number of a chat or @name of a channel")
	}
	if to := c.Watch.Webhook; to != "" {
		if u, err := url.Parse(to); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
			bad("WATCH_WEBHOOK", "must be an address like https://example.com/hook")
		}
	}
	if text := get("WATCH_CHANNELS", ""); text != "" {
		if c.Watch.Channels, err = agentproto.DecodeWatch(text); err != nil {
			bad("WATCH_CHANNELS", "must be copied whole from Kazami → Hosts → Add host. If it is, update the agent: it does not know this type of channel")
		}
	}
	if c.Watch.After, err = time.ParseDuration(get("WATCH_AFTER", "3m")); err != nil || c.Watch.After < minWatch || c.Watch.After > maxWatch {
		bad("WATCH_AFTER", "must be a time from 1m to 24h, for example 3m")
	}
	if !watch.ValidLang(c.Watch.Lang) {
		bad("WATCH_LANG", "must be one of %s", strings.Join(watch.Langs, ", "))
	}
	if c.Watch.On() && c.Kubernetes != "" {
		bad("WATCH_TELEGRAM_TOKEN", "and other KAZAMI_WATCH_… do not work in Kubernetes, every node would write: use an agent on another machine")
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		bad("LOG_LEVEL", "must be debug, info, warn or error")
	}
	return c, errors.Join(errs...)
}

// network reads a network or one address.
func network(text string) (netip.Prefix, error) {
	if a, err := netip.ParseAddr(text); err == nil {
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()), nil
	}
	p, err := netip.ParsePrefix(text)
	return p.Masked(), err
}

// defaultRoot is /host in a container, where the whole machine is mounted there, and / otherwise.
func defaultRoot() string {
	if _, err := os.Stat("/host/proc/stat"); err == nil {
		return "/host"
	}
	return "/"
}

// Secret reads a password from a file of one folder of the machine. Only its owner puts files there,
// so the hub cannot ask for any other file.
func (c Config) Secret(name string) (string, error) {
	if !agentproto.ValidSecretFile(name) {
		return "", errors.New("not a name of a file")
	}
	root, err := os.OpenRoot(c.OnHost(agentproto.SecretFolder))
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSecret {
		return "", fmt.Errorf("%s is not a small file", name)
	}
	raw, err := root.ReadFile(name)
	return strings.TrimRight(string(raw), "\r\n"), err
}

// OnHost returns the path of a file of the machine.
func (c Config) OnHost(path string) string { return filepath.Join(c.HostRoot, path) }
