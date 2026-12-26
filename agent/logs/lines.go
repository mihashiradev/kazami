package logs

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/agent/wire"
)

const (
	maxRecord = 64 << 10
	// joinWithin is how close the lines of one message are, for example of a stack trace.
	joinWithin = 200 * time.Millisecond
	cut        = " …[cut]"
	// lookAt is how much of a line is searched for its level.
	lookAt = 2048
)

var (
	// {"level":"warn"}, {"severity":"ERROR"}, {"level":50}, level=info
	field = regexp.MustCompile(`(?i)(?:"(?:level|lvl|severity|log\.level|levelname|loglevel)"\s*:\s*"?|(?:^|\s)(?:level|lvl|severity)=\s*"?)([a-z]+|\d+)`)
	// ERROR something, [error] something, 2026-01-02 WARN something
	word = regexp.MustCompile(`\b(?:TRACE|DEBUG|DBG|INFO|NOTICE|WARN|WARNING|WRN|ERR|ERROR|SEVERE|CRIT|CRITICAL|ALERT|EMERG|FATAL|PANIC)\b|\[(?:trace|debug|info|notice|warn|warning|error|crit|alert|emerg|fatal|Warning|Note|Error)\]|^(?:[Tt]race|[Dd]ebug|[Ii]nfo|[Ww]arning|[Ww]arn|[Ee]rror|[Ff]atal|[Pp]anic|panic):`)
	// I0102 15:04:05 of Kubernetes, E/Tag of Android
	letter = regexp.MustCompile(`^([TDIWEF])(?:\d{4}\s|/)`)
)

var levels = map[string]wire.Severity{
	"trace": wire.Debug, "debug": wire.Debug, "dbg": wire.Debug, "t": wire.Debug, "d": wire.Debug, "verbose": wire.Debug,
	"info": wire.Info, "notice": wire.Info, "note": wire.Info, "i": wire.Info, "information": wire.Info, "informational": wire.Info,
	"warn": wire.Warn, "warning": wire.Warn, "wrn": wire.Warn, "w": wire.Warn,
	"err": wire.Error, "error": wire.Error, "severe": wire.Error, "crit": wire.Error, "critical": wire.Error, "alert": wire.Error,
	"emerg": wire.Error, "emergency": wire.Error, "fatal": wire.Error, "panic": wire.Error, "dpanic": wire.Error, "e": wire.Error, "f": wire.Error,
}

// Level finds the level of a line. A line without one is information, even in stderr: many
// programs write everything there.
func Level(line string) wire.Severity {
	line = line[:min(len(line), lookAt)]
	if m := field.FindStringSubmatch(line); m != nil {
		if s, ok := levels[strings.ToLower(m[1])]; ok {
			return s
		}
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 10 && n <= 60 { // as pino and bunyan number them
			switch {
			case n < 30:
				return wire.Debug
			case n < 40:
				return wire.Info
			case n < 50:
				return wire.Warn
			}
			return wire.Error
		}
	}
	if m := letter.FindStringSubmatch(line); m != nil {
		return levels[strings.ToLower(m[1])]
	}
	if m := word.FindString(line[:min(len(line), 200)]); m != "" {
		return levels[strings.ToLower(strings.Trim(m, "[]:"))]
	}
	return wire.Info
}

// goesOn reports whether a line continues the previous one.
func goesOn(line string) bool {
	if line == "" {
		return false
	}
	return line[0] == ' ' || line[0] == '\t' || strings.HasPrefix(line, "at ") || strings.HasPrefix(line, "Caused by") || strings.HasPrefix(line, "... ")
}

// joiner builds records from lines of one stream. A long line comes in pieces, and the lines of
// a stack trace belong to one record.
type joiner struct {
	attrs []wire.Label
	emit  func(wire.Record, string)
	// more tells which lines go on with the previous one, goesOn if it is not set.
	more func(line string) bool

	open    bool
	text    strings.Builder
	first   time.Time // of the record
	last    time.Time // of the last piece
	mark    string
	partial bool
	came    time.Time
}

func (j *joiner) add(at time.Time, text string, partial bool, mark string) {
	text = wire.Plain(text)
	piece := j.open && j.partial
	next := goesOn
	if j.more != nil {
		next = j.more
	}
	if j.open && !piece && (!next(text) || at.Sub(j.last) > joinWithin) {
		j.flush()
	}
	if !j.open {
		j.open, j.first = true, at
	} else if !piece {
		j.write("\n")
	}
	j.write(text)
	j.last, j.partial, j.mark, j.came = at, partial, mark, time.Now()
}

func (j *joiner) write(s string) {
	free := maxRecord - j.text.Len()
	switch {
	case free <= 0:
		return
	case len(s) > free:
		s = strings.ToValidUTF8(s[:free], "") + cut
	}
	j.text.WriteString(s)
}

func (j *joiner) flush() {
	if !j.open {
		return
	}
	body := strings.TrimRight(j.text.String(), " \t\r\n")
	at, mark := j.first, j.mark
	j.open, j.partial = false, false
	j.text.Reset()
	r := wire.Record{TimeNs: at.UnixNano(), Body: body, Attrs: j.attrs}
	if body != "" {
		r.Severity = Level(body)
	}
	j.emit(r, mark)
}

// flushQuiet ends a record to which nothing has been added for a while.
func (j *joiner) flushQuiet() {
	if j.open && time.Since(j.came) > joinWithin {
		j.flush()
	}
}
