package logs

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"

	"github.com/mihashiradev/kazami/agent/wire"
)

func TestLevel(t *testing.T) {
	for line, want := range map[string]wire.Severity{
		"started":                            wire.Info,
		`{"level":"warn","msg":"error"}`:     wire.Warn,
		`{"msg":"x", "severity": "ERROR"}`:   wire.Error,
		`{"level":50,"msg":"pino"}`:          wire.Error,
		`{"level":30}`:                       wire.Info,
		`{"levelname":"DEBUG"}`:              wire.Debug,
		`ts=1 level=error msg="no"`:          wire.Error,
		`time=1 lvl="debug" x`:               wire.Debug,
		"2026-01-02 10:00:00 WARN disk":      wire.Warn,
		"2026/01/02 10:00:00 [error] 7#7: x": wire.Error,
		"E0102 15:04:05.000000 1 a.go] x":    wire.Error,
		"I0102 15:04:05.000000 1 a.go] x":    wire.Info,
		"W/Tag: x":                           wire.Warn,
		"panic: runtime error":               wire.Error,
		"Error: cannot connect":              wire.Error,
		"INFORMATION about errors":           wire.Info,
		"no errors were found":               wire.Info,
		"FATAL:  role does not exist":        wire.Error,
		"sublevel=error":                     wire.Info,
		strings.Repeat("x", 300) + " ERROR":  wire.Info,
	} {
		require.Equal(t, want, Level(line), line)
	}
}

func TestJoiner(t *testing.T) {
	type rec struct {
		at   int64
		body string
		mark string
	}
	var got []rec
	j := &joiner{emit: func(r wire.Record, mark string) { got = append(got, rec{r.TimeNs, r.Body, mark}) }}
	at := func(ms int64) time.Time { return time.UnixMilli(ms) }
	j.add(at(0), "Exception in thread", false, "0")
	j.add(at(1), "  at Main.run", false, "1")
	j.add(at(2), "Caused by: x", false, "2")
	j.add(at(3), "next", false, "3")
	j.add(at(500), "  later", false, "4") // too late to belong to it
	j.add(at(501), "long ", true, "5")
	j.add(at(900), "piece ", true, "6")
	j.add(at(901), "end", false, "7")
	j.add(at(902), "\x1b[31mred\x1b[0m \xff", false, "8")
	j.flushQuiet()
	require.Len(t, got, 4, "the last one may go on")
	j.flush()
	j.flush()
	require.Equal(t, []rec{
		{0, "Exception in thread\n  at Main.run\nCaused by: x", "2"},
		{3e6, "next", "3"},
		{500e6, "  later", "4"},
		{501e6, "long piece end", "7"},
		{902e6, "red �", "8"},
	}, got)

	got = nil
	for range 10 {
		j.add(at(1000), strings.Repeat("ю", 5000), true, "9")
	}
	j.flush()
	require.Len(t, got, 1)
	require.LessOrEqual(t, len(got[0].body), maxRecord+len(cut))
	require.True(t, strings.HasSuffix(got[0].body, cut))
}

func TestJournalEntry(t *testing.T) {
	r, cursor, ok := entry([]byte(`{"__CURSOR":"s=1","__REALTIME_TIMESTAMP":"1700000000123456","MESSAGE":"Started x.","PRIORITY":"4","_SYSTEMD_UNIT":"x.service","SYSLOG_IDENTIFIER":"systemd","_PID":"1"}`))
	require.True(t, ok)
	require.Equal(t, "s=1", cursor)
	require.Equal(t, wire.Record{TimeNs: 1700000000123456000, Severity: wire.Warn, Body: "Started x.", Attrs: []wire.Label{
		{Name: "unit", Value: "x.service"}, {Name: "identifier", Value: "systemd"}, {Name: "pid", Value: "1"},
	}}, r)

	// Bytes, repeated fields and nothing at all.
	r, _, ok = entry([]byte(`{"__CURSOR":"s=2","__REALTIME_TIMESTAMP":"1","MESSAGE":[104,105,255],"SYSLOG_IDENTIFIER":["a","b"],"PRIORITY":null}`))
	require.True(t, ok)
	require.Equal(t, "hi�", r.Body)
	require.Equal(t, "a", r.Attrs[1].Value)
	require.Equal(t, wire.Info, r.Severity)

	r, cursor, ok = entry([]byte(`{"__CURSOR":"s=3","__REALTIME_TIMESTAMP":"1","MESSAGE":"x","CONTAINER_ID":"abc"}`))
	require.True(t, ok)
	require.Equal(t, "s=3", cursor)
	require.Empty(t, r.Body)
	_, _, ok = entry([]byte(`{"MESSAGE":"no cursor"}`))
	require.False(t, ok)
	_, _, ok = entry([]byte(`{`))
	require.False(t, ok)
}

func TestSyslogLine(t *testing.T) {
	zone := time.FixedZone("x", 2*3600)
	now := time.Date(2026, 1, 1, 0, 5, 0, 0, zone)
	r := syslogLine("Dec 31 23:59:58 web sshd[42]: error: no", now)
	require.Equal(t, time.Date(2025, 12, 31, 23, 59, 58, 0, zone).UnixNano(), r.TimeNs)
	require.Equal(t, "error: no", r.Body)
	require.Equal(t, []wire.Label{{Name: "identifier", Value: "sshd"}, {Name: "pid", Value: "42"}}, r.Attrs)
	r = syslogLine("2026-01-01T00:00:00.5+02:00 web kernel: oops", now)
	require.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 5e8, zone).UnixNano(), r.TimeNs)
	require.Equal(t, "oops", r.Body)
	r = syslogLine("something else", now)
	require.Equal(t, now.UnixNano(), r.TimeNs)
	require.Equal(t, "something else", r.Body)
}

func TestFileIsFollowedOverRotation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "var/log/syslog")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	write := func(text string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		require.NoError(t, err)
		_, err = f.WriteString(text)
		require.NoError(t, errors.Join(err, f.Close()))
	}
	write("old line\n")

	var mu sync.Mutex
	var got []string
	positions, err := OpenPositions("")
	require.NoError(t, err)
	start := func() (stop func()) {
		c := New(Options{Positions: positions, HostRoot: root, Log: slog.New(slog.DiscardHandler), Push: func(body []byte, saved func()) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, bodies(t, body)...)
			saved()
		}})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); _ = c.file(ctx, path); c.batch.tick() }()
		go c.batch.run(ctx)
		return func() { cancel(); <-done }
	}
	has := func(want ...string) {
		t.Helper()
		require.Eventually(t, func() bool { mu.Lock(); defer mu.Unlock(); return slices.Equal(want, got) }, 10*time.Second, 20*time.Millisecond, "%v", got)
	}
	stop := start()
	time.Sleep(100 * time.Millisecond) // the file is open now
	write("one\ntwo\nthr")
	has("one", "two")
	write("ee\n")
	has("one", "two", "three")
	stop()

	// Nothing is lost or repeated while the agent is away.
	write("four\n")
	stop = start()
	defer func() { stop() }()
	has("one", "two", "three", "four")
	if runtime.GOOS == "windows" {
		return // an open file cannot be renamed there
	}
	require.NoError(t, os.Rename(path, path+".1"))
	write("five\n")
	has("one", "two", "three", "four", "five")
}

func bodies(t *testing.T, body []byte) (out []string) {
	t.Helper()
	z, err := zstd.NewReader(nil)
	require.NoError(t, err)
	defer z.Close()
	raw, err := z.DecodeAll(body, nil)
	require.NoError(t, err)
	req := plogotlp.NewExportRequest()
	require.NoError(t, req.UnmarshalProto(raw))
	for _, res := range req.Logs().ResourceLogs().All() {
		for _, scope := range res.ScopeLogs().All() {
			for _, r := range scope.LogRecords().All() {
				out = append(out, r.Body().Str())
			}
		}
	}
	return out
}

func TestPositions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "positions.json")
	p, err := OpenPositions(path)
	require.NoError(t, err)
	first := p.Begin(time.Unix(100, 0))
	p.Set(map[string]string{"a": "5", "b": "6"})
	p.Keep(func(key string) bool { return key == "a" })
	require.NoError(t, p.Save())
	p, err = OpenPositions(path)
	require.NoError(t, err)
	require.True(t, first.Equal(p.Begin(time.Unix(200, 0))), "the beginning does not move")
	require.Equal(t, time.Unix(0, 5), p.Time("a"))
	require.True(t, p.Time("b").IsZero())
	require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
	p, err = OpenPositions(path)
	require.NoError(t, err)
	require.Empty(t, p.Get("a"))
}
