package logs

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// stampWithin is how much of a line is searched for its time.
	stampWithin = 300
	// quarter is what time zones differ by.
	quarter = 15 * time.Minute
	// Lines of a living file are written now. A time that is further away is about something else.
	liveWithin = time.Hour
	// A line that waited for the agent is not older than this.
	waitedWithin = 7 * 24 * time.Hour
)

var (
	jsonTime = regexp.MustCompile(`"(?:time|ts|timestamp|@timestamp|datetime|@t|date)"\s*:\s*(?:"([^"]{1,40})"|(\d{10,19}(?:\.\d+)?))`)
	// 2026-01-02T15:04:05.123Z, 2026/01/02 15:04:05, 2026-01-02 15:04:05,123 +0200
	isoTime = regexp.MustCompile(`(\d{4})[-/](\d\d)[-/](\d\d)[T ](\d\d):(\d\d):(\d\d)(?:[.,](\d{1,9}))?(?: ?(Z|UTC|GMT)\b| ?([+-]\d\d):?(\d\d)\b|([+-]\d\d)\b)?`)
	// 02/Jan/2026:15:04:05 +0200 of web servers
	webTime = regexp.MustCompile(`\d\d/[A-Z][a-z]{2}/\d{4}:\d\d:\d\d:\d\d [+-]\d{4}`)
	// 02 Jan 2026 15:04:05.123 of Redis
	dayTime = regexp.MustCompile(`\b(\d\d [A-Z][a-z]{2} \d{4} \d\d:\d\d:\d\d)(\.\d{1,9})?`)
)

// clock finds out when the lines of one file were written.
type clock struct {
	zone *time.Location // of the machine
	// shift is what must be added to a time without a zone: many programs write UTC on a machine with
	// another zone and do not tell.
	shift   time.Duration
	learned bool
	// begins means that lines of this file begin with a time, so a line without one goes on with the
	// previous message.
	begins bool

	// The last line and its time: every line is looked at several times.
	line  string
	known stamp
	has   bool
}

// stamp is a time from a line.
type stamp struct {
	at    time.Time
	zoned bool // the line tells the zone
	first bool // the line begins with it
}

func digits(s string) int {
	n, _ := strconv.Atoi(s) // the pattern lets only digits through
	return n
}

func fraction(s string) int {
	return digits((s + "000000000")[:9])
}

func iso(s string, zone *time.Location) (stamp, bool) {
	m := isoTime.FindStringSubmatchIndex(s)
	if m == nil {
		return stamp{}, false
	}
	part := func(i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return s[m[2*i]:m[2*i+1]]
	}
	zoned := true
	switch hours := part(9) + part(11); {
	case part(8) != "":
		zone = time.UTC
	case hours != "":
		east := digits(hours[1:])*3600 + digits(part(10))*60
		if hours[0] == '-' {
			east = -east
		}
		zone = time.FixedZone("", east)
	default:
		zoned = false
	}
	month, day := digits(part(2)), digits(part(3))
	if month < 1 || month > 12 || day < 1 || day > 31 || digits(part(4)) > 23 {
		return stamp{}, false
	}
	at := time.Date(digits(part(1)), time.Month(month), day, digits(part(4)), digits(part(5)), digits(part(6)), fraction(part(7)), zone)
	return stamp{at: at, zoned: zoned, first: m[0] <= 1}, true
}

// find reads the time of a line.
func (c *clock) find(line string, now time.Time) (stamp, bool) {
	if line != c.line {
		c.line = line
		c.known, c.has = c.parse(line, now)
	}
	return c.known, c.has
}

func (c *clock) parse(line string, now time.Time) (stamp, bool) {
	if strings.HasPrefix(line, "{") {
		m := jsonTime.FindStringSubmatch(line[:min(len(line), lookAt)])
		if m == nil {
			return stamp{}, false
		}
		if m[1] != "" {
			return iso(m[1], c.zone)
		}
		n, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return stamp{}, false
		}
		for n > 1e11 { // milliseconds, microseconds or nanoseconds
			n /= 1000
		}
		return stamp{at: time.UnixMicro(int64(n * 1e6)), zoned: true}, true
	}
	line = line[:min(len(line), stampWithin)]
	if s, ok := iso(line, c.zone); ok {
		return s, true
	}
	if m := webTime.FindString(line); m != "" {
		if at, err := time.Parse("02/Jan/2006:15:04:05 -0700", m); err == nil {
			return stamp{at: at, zoned: true}, true
		}
	}
	if len(line) > 15 {
		if at, err := time.ParseInLocation(time.Stamp, line[:15], c.zone); err == nil {
			return stamp{at: yearOf(at, now.In(c.zone)), first: true}, true
		}
	}
	if m := dayTime.FindStringSubmatchIndex(line); m != nil {
		text := line[m[0]:m[1]]
		if at, err := time.ParseInLocation("02 Jan 2006 15:04:05", text, c.zone); err == nil { // it takes a fraction too
			return stamp{at: at, first: m[0] == 0}, true
		}
	}
	return stamp{}, false
}

// yearOf adds the year that syslog does not write.
func yearOf(at, now time.Time) time.Time {
	at = at.AddDate(now.Year()-at.Year(), 0, 0)
	if at.After(now.Add(24 * time.Hour)) { // December seen in January
		at = at.AddDate(-1, 0, 0)
	}
	return at
}

// learn finds the zone of a file by a line that is known to be written at some moment.
func (c *clock) learn(line string, written time.Time) {
	s, ok := c.find(line, written)
	if !ok {
		return
	}
	c.begins = c.begins || s.first
	if s.zoned || c.learned {
		return
	}
	shift := written.Sub(s.at).Round(quarter)
	if rest := written.Sub(s.at) - shift; rest.Abs() < 5*time.Minute && shift.Abs() <= 14*time.Hour {
		c.shift, c.learned = shift, true
	}
}

// read tells when a line was written. live means that it was written just now, otherwise it is not
// younger than changed, the time of the last change of the file. own is false if the line says nothing.
func (c *clock) read(line string, live bool, now, changed time.Time) (at time.Time, own bool) {
	if live {
		c.learn(line, now)
	}
	s, ok := c.find(line, now)
	if ok {
		c.begins = c.begins || s.first
		if !s.zoned {
			s.at = s.at.Add(c.shift)
		}
	}
	switch {
	case live && (!ok || now.Sub(s.at).Abs() > liveWithin):
		return now, false
	case !ok || now.Sub(s.at) > waitedWithin || s.at.After(now.Add(time.Minute)):
		if changed.IsZero() || changed.After(now) {
			changed = now
		}
		return changed, false
	case s.at.After(now):
		return now, true
	}
	return s.at, true
}
