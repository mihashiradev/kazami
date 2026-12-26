package config

import (
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func env(pairs ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		m["KAZAMI_"+pairs[i]] = pairs[i+1]
	}
	return func(name string) string { return m[name] }
}

func TestActionsAreOffByDefault(t *testing.T) {
	base := []string{"HUB", "https://kazami.example.com", "TOKEN", "kz_ing_x"}
	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		c, err := Load(env(append(base, "ACTIONS", value)...))
		require.NoError(t, err)
		require.Equal(t, want, c.Actions)
	}
	_, err := Load(env(append(base, "ACTIONS", "please")...))
	require.ErrorContains(t, err, "KAZAMI_ACTIONS")
}

func TestScrapeAllow(t *testing.T) {
	base := []string{"HUB", "https://kazami.example.com", "TOKEN", "kz_ing_x"}
	c, err := Load(env(base...))
	require.NoError(t, err)
	require.True(t, c.Scrape, "programs of the machine itself need no permission")
	require.Empty(t, c.Allow)
	c, err = Load(env(append(base, "SCRAPE_ALLOW", "10.0.5.7/24, 10.0.6.7,fd00::/64")...))
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.0.5.0/24"), netip.MustParsePrefix("10.0.6.7/32"), netip.MustParsePrefix("fd00::/64")}, c.Allow)
	c, err = Load(env(append(base, "SCRAPE_ALLOW", "off")...))
	require.NoError(t, err)
	require.False(t, c.Scrape)
	_, err = Load(env(append(base, "SCRAPE_ALLOW", "db.local")...))
	require.ErrorContains(t, err, "KAZAMI_SCRAPE_ALLOW")
}

func TestChecksAllow(t *testing.T) {
	base := []string{"HUB", "https://kazami.example.com", "TOKEN", "kz_ing_x"}
	c, err := Load(env(base...))
	require.NoError(t, err)
	require.True(t, c.Checks)
	require.Empty(t, c.ChecksNets)
	c, err = Load(env(append(base, "CHECKS_ALLOW", "10.0.5.0/24")...))
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.0.5.0/24")}, c.ChecksNets)
	c, err = Load(env(append(base, "CHECKS_ALLOW", "off")...))
	require.NoError(t, err)
	require.False(t, c.Checks)
	_, err = Load(env(append(base, "CHECKS_ALLOW", "db.local")...))
	require.ErrorContains(t, err, "KAZAMI_CHECKS_ALLOW")
}

func TestLogsAllow(t *testing.T) {
	base := []string{"HUB", "https://kazami.example.com", "TOKEN", "kz_ing_x"}
	for value, want := range map[string][]string{
		"": {"/var/log"}, "/srv/shop/logs/, /opt/app/../app/log,/var/log": {"/var/log", "/srv/shop/logs", "/opt/app/log"}, "OFF": nil, "off,/srv/logs": nil, "/srv/logs,off": nil,
	} {
		c, err := Load(env(append(base, "LOGS_ALLOW", value)...))
		require.NoError(t, err)
		require.Equal(t, want, c.LogFolders, value)
	}
	for _, bad := range []string{"/", "/srv/..", "logs", "none"} {
		_, err := Load(env(append(base, "LOGS_ALLOW", bad)...))
		require.ErrorContains(t, err, "KAZAMI_LOGS_ALLOW", bad)
	}
}

func TestProcesses(t *testing.T) {
	base := []string{"HUB", "https://kazami.example.com", "TOKEN", "kz_ing_x"}
	for value, want := range map[string]string{"": "on", "ON": "on", "args": "args", "Off": "off"} {
		c, err := Load(env(append(base, "PROCESSES", value)...))
		require.NoError(t, err)
		require.Equal(t, want, c.Processes)
	}
	_, err := Load(env(append(base, "PROCESSES", "true")...))
	require.ErrorContains(t, err, "KAZAMI_PROCESSES")
}

func TestLoad(t *testing.T) {
	c, err := Load(env("HUB", "https://hub.example.com/", "TOKEN", "kz_ing_x"))
	require.NoError(t, err)
	require.Equal(t, "https://hub.example.com", c.Hub.String())
	require.Equal(t, 30*time.Second, c.Replay)
	require.Equal(t, int64(256<<20), c.BufferBytes)
	require.Equal(t, slog.LevelInfo, c.LogLevel)
	require.Empty(t, c.Tags)

	c, err = Load(env("HUB", "http://10.0.0.1:8080", "TOKEN", "kz_ing_x", "TAGS", "a, b,,", "REPLAY_WINDOW", "0", "INSECURE_SKIP_VERIFY", "true", "LOG_LEVEL", "debug", "BUFFER_MB", "1"))
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, c.Tags)
	require.Zero(t, c.Replay)
	require.True(t, c.Insecure)

	_, err = Load(env())
	require.ErrorContains(t, err, "KAZAMI_HUB is not set")
	require.ErrorContains(t, err, "KAZAMI_TOKEN is not set")
	_, err = Load(env("HUB", "hub.example.com", "TOKEN", "secret", "REPLAY_WINDOW", "1", "BUFFER_MB", "0", "INSECURE_SKIP_VERIFY", "maybe", "LOG_LEVEL", "loud"))
	for _, name := range []string{"HUB", "TOKEN", "REPLAY_WINDOW", "BUFFER_MB", "INSECURE_SKIP_VERIFY", "LOG_LEVEL"} {
		require.ErrorContains(t, err, "KAZAMI_"+name)
	}
	require.NotContains(t, err.Error(), "secret")
}

func TestExporters(t *testing.T) {
	base := []string{"HUB", "https://kazami.example.com", "TOKEN", "kz_ing_x"}
	own := filepath.Join(t.TempDir(), "my-exporter")
	require.NoError(t, os.WriteFile(own, nil, 0o600))
	c, err := Load(env(append(base, "EXPORTER_POSTGRES", own)...))
	require.NoError(t, err)
	require.Equal(t, own, c.Exporters["postgres"])
	_, err = Load(env(append(base, "EXPORTER_MYSQL", own+"2", "EXPORTER_REDIS", "redis_exporter")...))
	require.ErrorContains(t, err, "KAZAMI_EXPORTER_MYSQL")
	require.ErrorContains(t, err, "KAZAMI_EXPORTER_REDIS")
}

// The hub names a file, and it must not get any other one.
func TestSecret(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "etc", "kazami", "secrets")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "shop-db"), []byte("pa ss\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "big"), make([]byte, maxSecret+1), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "etc", "shadow"), []byte("root"), 0o600))
	c := Config{HostRoot: root}
	got, err := c.Secret("shop-db")
	require.NoError(t, err)
	require.Equal(t, "pa ss", got)
	for _, name := range []string{"", "nothing", "big", "../../shadow", "..", ".", "/etc/shadow", `..\..\shadow`} {
		_, err := c.Secret(name)
		require.Error(t, err, name)
	}
	if os.Symlink(filepath.Join(root, "etc", "shadow"), filepath.Join(dir, "link")) == nil {
		_, err = c.Secret("link")
		require.Error(t, err, "a link does not lead out of the folder")
	}
}

func TestWatch(t *testing.T) {
	base := []string{"HUB", "https://kazami.example.com", "TOKEN", "kz_ing_x"}
	bot := "123456:AAAAAAAAAAAAAAAAAAAAAAAAA"
	c, err := Load(env(base...))
	require.NoError(t, err)
	require.False(t, c.Watch.On())
	c, err = Load(env(append(base, "WATCH_TELEGRAM_TOKEN", bot, "WATCH_TELEGRAM_CHAT", "-100123", "WATCH_AFTER", "5m", "WATCH_LANG", "UK")...))
	require.NoError(t, err)
	require.True(t, c.Watch.On())
	require.Equal(t, 5*time.Minute, c.Watch.After)
	require.Equal(t, "uk", c.Watch.Lang)
	given := []agentproto.WatchChannel{{ID: "1", Type: "ntfy", URL: "https://ntfy.sh", Topic: "ops", Resolved: true}}
	c, err = Load(env(append(base, "WATCH_CHANNELS", agentproto.EncodeWatch(given))...))
	require.NoError(t, err)
	require.Equal(t, given, c.Watch.Channels)
	for name, pairs := range map[string][]string{
		"WATCH_TELEGRAM_CHAT":  {"WATCH_TELEGRAM_TOKEN", bot},
		"WATCH_TELEGRAM_TOKEN": {"WATCH_TELEGRAM_TOKEN", "topsecret", "WATCH_TELEGRAM_CHAT", "1"},
		"WATCH_WEBHOOK":        {"WATCH_WEBHOOK", "topsecret"},
		"WATCH_CHANNELS":       {"WATCH_CHANNELS", "topsecret"},
		"WATCH_AFTER":          {"WATCH_AFTER", "5s"},
		"WATCH_LANG":           {"WATCH_LANG", "xx"},
		"do not work in Kub":   {"WATCH_WEBHOOK", "https://example.com/hook", "KUBERNETES", "cluster"},
	} {
		_, err := Load(env(append(base, pairs...)...))
		require.ErrorContains(t, err, name)
		require.NotContains(t, err.Error(), "topsecret")
	}
}
