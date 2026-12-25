package config

import (
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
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
