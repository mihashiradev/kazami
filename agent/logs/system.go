package logs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	restartJournal = 10 * time.Second
	pollFile       = time.Second
	maxEntry       = 1 << 20
)

// errNoSystemLog is not a problem: small systems and Docker Desktop have no log at all.
var errNoSystemLog = errors.New("there is neither a journal nor /var/log/syslog")

// system reads the journal of systemd, or the file of syslog where there is no journal.
func (c *Collector) system(ctx context.Context, since time.Time) {
	said := ""
	for ctx.Err() == nil {
		err := c.systemOnce(ctx, since)
		if ctx.Err() != nil {
			return
		}
		if text := err.Error(); text != said {
			c.Log.Warn("the system log is not readable", "error", err)
			said = text
		}
		if errors.Is(err, errNoSystemLog) {
			err = nil
		}
		c.problem(agentproto.ProblemJournal, err)
		select {
		case <-ctx.Done():
		case <-time.After(restartJournal):
		}
	}
}

func (c *Collector) systemOnce(ctx context.Context, since time.Time) error {
	for _, dir := range []string{"var/log/journal", "run/log/journal"} { // the second one lives until a restart
		dir = filepath.Join(c.HostRoot, dir)
		if found, _ := filepath.Glob(filepath.Join(dir, "*", "*.journal")); len(found) > 0 {
			return c.journal(ctx, dir, since)
		}
	}
	for _, name := range []string{"syslog", "messages"} {
		path := filepath.Join(c.HostRoot, "var/log", name)
		if _, err := os.Stat(path); err == nil {
			return c.file(ctx, path)
		}
	}
	return errNoSystemLog
}

func (c *Collector) systemResource() []wire.Label {
	return []wire.Label{{Name: "kazami.source", Value: "system"}, {Name: "host.id", Value: c.HostID}}
}

// journal follows journalctl: reading the files needs its library, which is not for Go.
func (c *Collector) journal(ctx context.Context, dir string, since time.Time) error {
	args := []string{
		"--directory=" + dir, "--output=json", "--follow", "--no-tail", "--all", "--quiet",
		"--output-fields=MESSAGE,PRIORITY,_SYSTEMD_UNIT,SYSLOG_IDENTIFIER,_PID,CONTAINER_ID",
	}
	if cursor := c.Positions.Get(keyJournal); cursor != "" {
		args = append(args, "--after-cursor="+cursor)
	} else {
		args = append(args, fmt.Sprintf("--since=@%d", since.Unix()))
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, "journalctl", args...) //nolint:gosec // our own arguments
	var problems bytes.Buffer
	cmd.Stderr = &problems
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	in := bufio.NewReaderSize(out, 64<<10)
	resource, first := c.systemResource(), true
	for {
		var line []byte
		if line, err = readEntry(in); err != nil {
			break
		}
		if first {
			first = false
			c.problem(agentproto.ProblemJournal, nil)
		}
		if r, cursor, ok := entry(line); ok {
			c.batch.add(keyJournal, resource, r, cursor)
		}
	}
	cancel()
	_ = cmd.Wait() // what it wrote says more than its exit code
	if text := strings.TrimSpace(problems.String()); text != "" {
		return errors.New("journalctl: " + text)
	}
	if errors.Is(err, io.EOF) {
		return errors.New("journalctl has stopped")
	}
	return err
}

// readEntry reads a line; the end of a very long one is thrown away.
func readEntry(in *bufio.Reader) ([]byte, error) {
	var out []byte
	for {
		part, err := in.ReadSlice('\n')
		if len(out) < maxEntry {
			out = append(out, part...)
		}
		if err == nil {
			return out, nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
	}
}

// texts is a field of the journal: a text, a list of bytes if it is not UTF-8, or a list of values.
type texts string

func (t *texts) UnmarshalJSON(raw []byte) error {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		*t = texts(s)
		return nil
	}
	var codes []uint16 // a slice of bytes would be read as base64
	if json.Unmarshal(raw, &codes) == nil {
		b := make([]byte, len(codes))
		for i, n := range codes {
			b[i] = byte(n) //nolint:gosec // it is a byte
		}
		*t = texts(b)
		return nil
	}
	var many []texts
	if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
		*t = many[0]
	}
	return nil
}

func entry(line []byte) (r wire.Record, cursor string, ok bool) {
	var e struct {
		Cursor     string `json:"__CURSOR"`
		At         string `json:"__REALTIME_TIMESTAMP"`
		Message    texts  `json:"MESSAGE"`
		Priority   texts  `json:"PRIORITY"`
		Unit       texts  `json:"_SYSTEMD_UNIT"`
		Identifier texts  `json:"SYSLOG_IDENTIFIER"`
		PID        texts  `json:"_PID"`
		Container  texts  `json:"CONTAINER_ID"`
	}
	if json.Unmarshal(line, &e) != nil || e.Cursor == "" {
		return r, "", false
	}
	micro, err := strconv.ParseInt(e.At, 10, 64)
	if err != nil {
		return r, "", false
	}
	if e.Container != "" { // Docker writes it there, and it is read as the log of the container
		return r, e.Cursor, true
	}
	body := wire.Plain(strings.TrimRight(string(e.Message), "\r\n"))
	if len(body) > maxRecord {
		body = strings.ToValidUTF8(body[:maxRecord], "") + cut
	}
	r = wire.Record{TimeNs: micro * 1000, Body: body, Severity: priority(string(e.Priority)), Attrs: []wire.Label{
		{Name: "unit", Value: string(e.Unit)}, {Name: "identifier", Value: string(e.Identifier)}, {Name: "pid", Value: string(e.PID)},
	}}
	return r, e.Cursor, true
}

func priority(p string) wire.Severity {
	switch p {
	case "0", "1", "2", "3":
		return wire.Error
	case "4":
		return wire.Warn
	case "7":
		return wire.Debug
	}
	return wire.Info
}

// file follows a text file and notices when it is replaced by a new one.
func (c *Collector) file(ctx context.Context, path string) error {
	key := keyFile + path
	f, err := os.Open(path) //nolint:gosec // a log of the machine
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	at := info.Size() // the first time only new lines are read
	if saved, err := strconv.ParseInt(c.Positions.Get(key), 10, 64); err == nil {
		if at = saved; at > info.Size() {
			at = 0 // it is another file already
		}
	}
	c.problem(agentproto.ProblemJournal, nil)
	resource, zone := c.systemResource(), c.zone()
	read := func() error {
		if _, err := f.Seek(at, io.SeekStart); err != nil {
			return err
		}
		in := bufio.NewReaderSize(f, 64<<10)
		for ctx.Err() == nil {
			line, err := in.ReadString('\n')
			if err != nil { // the line is not finished yet
				return nil
			}
			at += int64(len(line))
			c.batch.add(key, resource, syslogLine(strings.TrimRight(line, "\r\n"), time.Now().In(zone)), strconv.FormatInt(at, 10))
		}
		return nil
	}
	for {
		if err := read(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollFile):
		}
		now, err := os.Stat(path)
		if err != nil {
			continue // it is being replaced
		}
		if !os.SameFile(info, now) || now.Size() < at {
			_ = read() // the last lines of the old file
			c.Positions.Set(map[string]string{key: "0"})
			return c.file(ctx, path)
		}
	}
}

// zone is the time zone of the machine: in a container it is another one.
func (c *Collector) zone() *time.Location {
	if raw, err := os.ReadFile(filepath.Join(c.HostRoot, "etc/localtime")); err == nil {
		if zone, err := time.LoadLocationFromTZData("host", raw); err == nil {
			return zone
		}
	}
	return time.UTC
}

// syslogLine reads "Jan  2 15:04:05 host program[12]: text" or the same with an ISO time.
func syslogLine(line string, now time.Time) wire.Record {
	line = wire.Plain(line)
	if len(line) > maxRecord {
		line = strings.ToValidUTF8(line[:maxRecord], "") + cut
	}
	r := wire.Record{TimeNs: now.UnixNano(), Body: line, Severity: Level(line)}
	rest := ""
	stamp, tail, _ := strings.Cut(line, " ")
	if at, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
		r.TimeNs, rest = at.UnixNano(), tail
	} else if len(line) > 16 {
		at, err := time.ParseInLocation(time.Stamp, line[:15], now.Location())
		if err != nil {
			return r
		}
		at = at.AddDate(now.Year()-at.Year(), 0, 0)
		if at.After(now.Add(24 * time.Hour)) { // December seen in January
			at = at.AddDate(-1, 0, 0)
		}
		r.TimeNs, rest = at.UnixNano(), line[16:]
	}
	_, rest, _ = strings.Cut(rest, " ") // the name of the machine
	program, text, ok := strings.Cut(rest, ": ")
	if !ok || strings.Contains(program, " ") {
		return r
	}
	name, pid, _ := strings.Cut(strings.TrimSuffix(program, "]"), "[")
	r.Body, r.Severity = text, Level(text)
	r.Attrs = []wire.Label{{Name: "identifier", Value: name}, {Name: "pid", Value: pid}}
	return r
}
