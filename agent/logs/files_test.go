package logs

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// machine is a host with files and an agent on it.
type machine struct {
	*testing.T
	root, state string
	c           *Collector
	f           *files
	got         []got
}

type got struct {
	name, path, body, level string
	at                      time.Time
}

func newMachine(t *testing.T, masks ...string) *machine {
	m := &machine{T: t, root: t.TempDir(), state: filepath.Join(t.TempDir(), "positions.json")}
	m.start(masks...)
	t.Cleanup(func() { m.f.end() })
	return m
}

func (m *machine) start(masks ...string) {
	positions, err := OpenPositions(m.state)
	require.NoError(m, err)
	unzip, err := zstd.NewReader(nil)
	require.NoError(m, err)
	m.c = New(Options{Positions: positions, HostRoot: m.root, HostID: "h", Folders: []string{"/var/log", "/srv/shop"}, Log: slog.New(slog.DiscardHandler), Push: func(body []byte, saved func()) {
		raw, err := unzip.DecodeAll(body, nil)
		require.NoError(m, err)
		req := plogotlp.NewExportRequest()
		require.NoError(m, req.UnmarshalProto(raw))
		for _, r := range req.Logs().ResourceLogs().All() {
			name, _ := r.Resource().Attributes().Get("kazami.log.name")
			path, _ := r.Resource().Attributes().Get("log.file.path")
			for _, s := range r.ScopeLogs().All() {
				for _, one := range s.LogRecords().All() {
					m.got = append(m.got, got{name.Str(), path.Str(), one.Body().Str(), one.SeverityText(), one.Timestamp().AsTime()})
				}
			}
		}
		saved()
	}})
	m.f = m.c.newFiles()
	m.ask(masks...)
}

func (m *machine) ask(masks ...string) {
	conf := &agentproto.LogConfig{LinesPerSecond: 1_000_000}
	for _, mask := range masks {
		conf.Files = append(conf.Files, &agentproto.LogFiles{Path: mask, Name: "shop"})
	}
	m.c.config.Store(conf)
	m.f.conf = conf
}

// restart stops the agent and starts another one with the same state.
func (m *machine) restart(while func(), masks ...string) {
	m.f.end()
	m.c.batch.tick()
	m.c.save()
	while()
	m.start(masks...)
}

func (m *machine) file(name string) string { return filepath.Join(m.root, filepath.FromSlash(name)) }

func (m *machine) write(name, text string) {
	path := m.file(name)
	require.NoError(m, os.MkdirAll(filepath.Dir(path), 0o750))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	require.NoError(m, err)
	_, err = f.WriteString(text)
	require.NoError(m, err)
	require.NoError(m, f.Close())
}

func (m *machine) move(from, to string) {
	require.NoError(m, os.Rename(m.file(from), m.file(to)))
}

// lines reads everything there is and returns it.
func (m *machine) lines() (out []string) {
	for m.f.poll() {
	}
	for _, one := range m.f.open {
		one.mu.Lock()
		one.lines.flush()
		one.mu.Unlock()
	}
	m.c.batch.tick()
	for _, g := range m.got {
		out = append(out, g.body)
	}
	m.got = nil
	return out
}

func (m *machine) code(mask string) string {
	m.f.tell()
	list, _ := m.c.Files()
	for _, s := range list {
		if s.GetPath() == mask {
			return s.GetCode()
		}
	}
	return "no such mask"
}

func now(back time.Duration) string {
	return time.Now().UTC().Add(-back).Format("2006-01-02T15:04:05.000Z")
}

const app, all = "/var/log/shop/app.log", "/var/log/shop/*.log*"

func TestFilesChosen(t *testing.T) {
	m := newMachine(t, app)
	m.f.scan()
	require.Equal(t, agentproto.LogFilesNone, m.code(app))

	// The file was there: only its last hour is worth sending.
	m.write(app, now(3*time.Hour)+" old\n"+now(10*time.Minute)+" fresh\n")
	m.restart(func() {}, "/var/log/shop/*.log")
	m.f.scan()
	require.Equal(t, []string{"fresh"}, rest(m.lines()))
	require.Empty(t, m.code("/var/log/shop/*.log"))

	m.write(app, now(0)+" one\nhalf")
	require.Equal(t, []string{"one"}, rest(m.lines()))
	m.write(app, " of a line\n")
	require.Equal(t, []string{"half of a line"}, m.lines())

	// A new file under the mask is read from its beginning, whatever it says about the time.
	m.write("/var/log/shop/new.log", "first\nsecond\n")
	m.f.scan()
	require.Equal(t, []string{"first", "second"}, m.lines())

	// What was not sent before is not sent after a restart either.
	m.restart(func() { m.write(app, now(2*time.Hour)+" while the agent slept\n") }, "/var/log/shop/*.log")
	m.f.scan()
	require.Equal(t, []string{"while the agent slept"}, rest(m.lines()))

	m.ask()
	m.f.scan()
	require.Empty(t, m.f.open)
	require.Empty(t, m.c.Positions.All(""))
}

// rest cuts off the time.
func rest(lines []string) (out []string) {
	for _, l := range lines {
		_, text, _ := strings.Cut(l, " ")
		out = append(out, text)
	}
	return out
}

func numbered(from, to int) (text string, lines []string) {
	for i := from; i < to; i++ {
		line := fmt.Sprintf("line %06d of the log of a shop", i)
		lines = append(lines, line)
		text += line + "\n"
	}
	return text, lines
}

func TestRotation(t *testing.T) {
	part := func(n int) (string, []string) { return numbered(n*100, n*100+100) }
	for _, mask := range []string{app, all} {
		for name, rotate := range map[string]func(m *machine){
			"renamed": func(m *machine) {
				if _, err := os.Stat(m.file(app + ".1")); err == nil {
					_ = os.Remove(m.file(app + ".2"))
					m.move(app+".1", app+".2")
				}
				m.move(app, app+".1")
			},
			"copied": func(m *machine) {
				raw, err := os.ReadFile(m.file(app))
				require.NoError(m, err)
				require.NoError(m, os.WriteFile(m.file(app+".1"), raw, 0o600))
				require.NoError(m, os.Truncate(m.file(app), 0))
			},
		} {
			for _, awake := range []bool{true, false} {
				t.Run(fmt.Sprint(mask, name, awake), func(t *testing.T) {
					t.Parallel()
					m := newMachine(t, mask)
					m.write("/var/log/shop/other.log", "something else that is long enough to be known\n")
					m.f.scan()
					m.lines()
					text, want := part(0)
					m.write(app, text)
					m.f.scan()
					require.Equal(t, want, m.lines())
					for i := 1; i < 5; i++ {
						tail, more := numbered(200*i, 200*i+100-i%3*10)
						head, next := part(2*i + 1)
						want := append(more, next...)
						if awake {
							m.write(app, tail)
							rotate(m)
							m.f.scan()
							m.f.poll()
							m.write(app, head)
						} else {
							m.restart(func() { m.write(app, tail); rotate(m); m.write(app, head) }, mask)
						}
						m.f.scan()
						got := m.lines()
						m.f.scan()
						got = append(got, m.lines()...)
						same(t, want, got, i)
					}
				})
			}
		}
	}
}

// same compares lines in any order and tells shortly what is wrong.
func same(t *testing.T, want, got []string, rotation int) {
	t.Helper()
	count := map[string]int{}
	for _, l := range want {
		count[l]--
	}
	for _, l := range got {
		count[l]++
	}
	lost, twice, example := 0, 0, ""
	for l, n := range count {
		if n != 0 {
			example = l
		}
		lost -= min(n, 0)
		twice += max(n, 0)
	}
	require.Zero(t, lost+twice, "rotation %d: %d lost, %d too many, like %q", rotation, lost, twice, example)
}

func TestCopying(t *testing.T) {
	m := newMachine(t, all)
	m.f.scan()
	text, want := numbered(0, 300)
	m.write(app, text)
	m.f.scan()
	require.Equal(t, want, m.lines())
	m.write(app+".1", text[:2000]) // the copy is not ready yet
	m.f.scan()
	require.Empty(t, m.lines())
	m.write(app+".1", text[2000:])
	m.f.scan()
	require.Empty(t, m.lines())
	require.Empty(t, m.code(all))
}

func TestMessages(t *testing.T) {
	m := newMachine(t, app)
	m.f.scan()
	stamp := func() string { return time.Now().UTC().Format("2006-01-02 15:04:05,000") }
	m.write(app, stamp()+" INFO started\n"+stamp()+" ERROR failed\nTraceback (most recent call last):\n  File \"a.py\", line 1\nValueError: no\n"+stamp()+" WARN next\n")
	m.f.scan()
	got := m.lines()
	require.Len(t, got, 3)
	require.Contains(t, got[1], "ERROR failed\nTraceback (most recent call last):\n  File \"a.py\", line 1\nValueError: no")

	long := strings.Repeat("x", 3*maxRecord)
	m.write(app, stamp()+" "+long+"\n"+stamp()+" short\n")
	got = m.lines()
	require.Len(t, got, 2)
	require.LessOrEqual(t, len(got[0]), maxRecord+len(cut))
	require.Contains(t, got[1], " short")
}

func TestLimits(t *testing.T) {
	m := newMachine(t, app)
	m.f.scan()
	m.f.conf.LinesPerSecond = 10
	text, _ := numbered(0, 200)
	m.write(app, text)
	m.f.scan()
	require.Len(t, m.lines(), 50, "a burst")
	time.Sleep(300 * time.Millisecond)
	require.NotEmpty(t, m.lines(), "nothing is lost, it only comes later")
	m.move(app, app+".1")
	m.write(app, "new\n")
	time.Sleep(200 * time.Millisecond)
	for _, l := range m.lines() {
		require.NotEqual(t, "new", l, "the old file is read first")
	}
}

func TestForbiddenFiles(t *testing.T) {
	m := newMachine(t)
	m.write("/etc/shadow", "root:secret\n")
	m.write("/var/log/ok.log", now(0)+" fine\n")
	m.write("/var/log/wtmp", "a\x00b\n")
	m.write("/var/log/old.log.1.gz", "zip\n")
	require.NoError(t, os.MkdirAll(m.file("/var/log/dir.log"), 0o750))
	links := os.Symlink(filepath.Join("..", "..", "etc", "shadow"), m.file("/var/log/link.log")) == nil
	want := map[string]string{
		"/etc/shadow": agentproto.LogFilesForbidden, "/var/log": agentproto.LogFilesForbidden, "/var/logs/x.log": agentproto.LogFilesForbidden,
		"/var/log/../../etc/shadow": agentproto.LogFilesFailed, "/*/shadow": agentproto.LogFilesForbidden,
		"/var/log/wtmp": agentproto.LogFilesBinary, "/var/log/none.log": agentproto.LogFilesNone, "/var/log/old.log.1.gz": agentproto.LogFilesNone, "/var/log/dir.log": agentproto.LogFilesNone, "/var/log/ok.log": "",
	}
	if links {
		want["/var/log/link.log"] = agentproto.LogFilesOutside
	}
	masks := []string{}
	for mask := range want {
		masks = append(masks, mask)
	}
	m.ask(masks...)
	m.f.scan()
	for mask, code := range want {
		require.Equal(t, code, m.code(mask), mask)
	}
	require.Equal(t, []string{"fine"}, rest(m.lines()))
}

func TestTooManyFiles(t *testing.T) {
	m := newMachine(t, "/srv/shop/*/*.log")
	for i := range maxFiles + 5 {
		m.write(fmt.Sprintf("/srv/shop/a/%03d.log", i), "x\n")
	}
	m.f.scan()
	require.Len(t, m.f.open, maxFiles)
	require.Equal(t, agentproto.LogFilesTooMany, m.code("/srv/shop/*/*.log"))
}

func TestDiscover(t *testing.T) {
	m := newMachine(t)
	for _, name := range []string{
		"/var/log/nginx/access.log", "/var/log/nginx/access.log.1", "/var/log/nginx/error.log.2.gz", "/var/log/syslog", "/var/log/journal/a/b.log", "/var/log/app-2026-01-02.log",
		"/var/log/postgresql/main", "/srv/shop/config.json", "/srv/shop/logs/requests.txt", "/srv/shop/worker.log", "/srv/shop/.git/logs/HEAD",
	} {
		m.write(name, "text\n")
	}
	m.write("/var/log/lastlog.bin", "a\x00\n")
	m.write("/var/log/ancient.log", "text\n")
	require.NoError(t, os.Chtimes(m.file("/var/log/ancient.log"), time.Time{}, time.Now().Add(-30*24*time.Hour)))
	require.Equal(t, []string{"/srv/shop/logs/requests.txt", "/srv/shop/worker.log", "/var/log/nginx/access.log", "/var/log/postgresql/main"}, m.c.lookAround(t.Context()))
}

func TestPlace(t *testing.T) {
	p, ok := parsePlace("1234")
	require.True(t, ok)
	require.Equal(t, place{at: 1234}, p)
	one := place{77, 77, 0xabc}
	p, ok = parsePlace(one.String())
	require.True(t, ok)
	require.Equal(t, one, p)
	for _, bad := range []string{"", "x", "-1", "1 2", "1 -2 a", "1 99999 a", "1 2 z"} {
		_, ok = parsePlace(bad)
		require.False(t, ok, bad)
	}
	at, err := lineAfter(strings.NewReader("abc\ndef"), 1)
	require.NoError(t, err)
	require.EqualValues(t, 4, at)
	require.Empty(t, lastLine(strings.NewReader(""), 0))
}

func TestClock(t *testing.T) {
	kyiv := time.FixedZone("", 2*3600)
	at := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	for line, want := range map[string]time.Time{
		`{"level":"info","time":"2026-01-02T15:04:05.5Z","msg":"x"}`:                  at.Add(500 * time.Millisecond),
		`{"ts":1767366245.25,"msg":"x"}`:                                              at.Add(250 * time.Millisecond),
		`{"msg":"x","time":1767366245000}`:                                            at,
		`2026-01-02T17:04:05+02:00 x`:                                                 at,
		`2026-01-02 17:04:05.000 x`:                                                   at,
		`[2026-01-02 15:04:05,000 +0000] x`:                                           at,
		`2026-01-02 15:04:05.000 UTC [12] LOG:  x`:                                    at,
		`2026-01-02 17:04:05.000+02 x`:                                                at,
		`2026/01/02 17:04:05 [error] 7#7: *1 x`:                                       at,
		`10.0.0.1 - - [02/Jan/2026:17:04:05 +0200] "GET / HTTP/1.1" 200 1 "-" "curl"`: at,
		`Jan  2 17:04:05 web-01 app: x`:                                               at,
		`1:M 02 Jan 2026 17:04:05.000 * Ready`:                                        at,
	} {
		c := clock{zone: kyiv}
		got, own := c.read(line, false, at.Add(time.Minute), at.Add(time.Minute))
		require.True(t, own, line)
		require.WithinDuration(t, want, got, time.Millisecond, line)
	}

	// A program writes UTC on a machine with another zone and does not tell.
	c := clock{zone: kyiv}
	c.learn("2026-01-02 15:04:00 last", at)
	got, _ := c.read("2026-01-02 14:00:00 an hour ago", false, at, at)
	require.Equal(t, at.Add(-time.Hour-4*time.Minute-5*time.Second), got.UTC())
	got, _ = c.read("2020-01-01 00:00:00 is the date of the report", true, at, at)
	require.Equal(t, at, got, "the line is about another time")
	got, own := c.read("no time", false, at, at.Add(-time.Minute))
	require.False(t, own)
	require.Equal(t, at.Add(-time.Minute), got)
	got, _ = c.read("2026-13-45 99:00:00 x", true, at, at)
	require.Equal(t, at, got)
}

func TestSyslogFile(t *testing.T) {
	m := newMachine(t)
	const path = "/var/log/syslog"
	line := func(text string) string {
		return time.Now().UTC().Format(time.Stamp) + " web-01 app[7]: " + text + "\n"
	}
	m.write(path, line("before the agent"))
	read := func(change func()) []string {
		ctx, stop := context.WithTimeout(t.Context(), 1300*time.Millisecond)
		defer stop()
		time.AfterFunc(200*time.Millisecond, change)
		require.ErrorIs(t, m.c.file(ctx, m.file(path)), context.DeadlineExceeded)
		return m.lines()
	}
	require.Equal(t, []string{"one"}, read(func() { m.write(path, line("one")) }))
	m.write(path, line("while it slept"))
	m.move(path, path+".1")
	m.write(path, line("in a new file"))
	require.Equal(t, []string{"in a new file", "cut"}, read(func() {
		require.NoError(t, os.Truncate(m.file(path), 0))
		m.write(path, line("cut"))
	}))
}

func TestOnHost(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "data", "log"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "var"), 0o750))
	if err := os.Symlink("/data/log", filepath.Join(root, "var", "log")); err != nil {
		t.Skip("no links here")
	}
	require.Equal(t, filepath.Join(root, "data", "log"), onHost(root, "/var/log"))
	require.Equal(t, filepath.Join(root, "srv", "x"), onHost(root, "/srv/x"))
}
