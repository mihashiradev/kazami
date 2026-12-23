package logs

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The steps after | count the lines that the search has found:
//
//	level:error | count by name
//	status:>=500 | top 10 path
//	service:api | p95(duration_ms) by path every 5m
//
// Steps are count, uniq, sum, avg, min, max, p1…p99, by, every, top, sort and limit.

const (
	maxCalls = 5
	maxBy    = 4
	maxFetch = 100_000 // groups that are read from the engine

	// MaxRows is how many groups an answer may have.
	MaxRows     = 1000
	defaultRows = 100
	defaultTop  = 10
	// MaxLines is how many groups an answer over time may have.
	MaxLines     = 50
	defaultLines = 10
	// MaxPoints is how many steps of time an answer may have.
	MaxPoints  = 1000
	autoPoints = 120
)

// Functions of steps. The other ones are p1…p99.
const (
	Count = "count"
	Uniq  = "uniq"
	Sum   = "sum"
	Avg   = "avg"
	Min   = "min"
	Max   = "max"
)

// Message is the text of a line when lines are counted by it.
const Message = "message"

// Mistakes in steps.
const (
	StepUnknown = "unknown" // there is no such step
	StepField   = "field"   // a field is needed here
	StepValue   = "value"   // a wrong number or period
	StepTwice   = "twice"   // the step is already there
	StepCount   = "count"   // nothing is counted
	StepMany    = "many"    // too many fields or functions
	StepShort   = "short"   // the period would have too many steps of time
	StepOne     = "one"     // only one function is possible here, without steps of time, sort and limit
	StepLive    = "live"    // a metric cannot be made of it line by line
)

// StepError is a mistake in the steps after |.
type StepError struct {
	Kind string
	Text string // the wrong part
}

func (e *StepError) Error() string { return fmt.Sprintf("mistake in a step (%s): %q", e.Kind, e.Text) }

// Call is a function that is counted for a group.
type Call struct {
	Fn    string
	Field string // empty only for count
}

func (c Call) String() string {
	if c.Field == "" {
		return c.Fn
	}
	return c.Fn + "(" + fieldText(c.Field) + ")"
}

// Stats is what to count.
type Stats struct {
	Calls []Call
	By    []string
	// Every splits the period into steps, 0 means one number for the whole period.
	Every time.Duration
	Auto  bool   // choose Every by the period
	Sort  string // a column, empty means the first function
	Asc   bool
	Limit int // 0 means the usual one
}

var (
	reField    = regexp.MustCompile(`^@?[\p{L}_][\p{L}\p{N}_.\-/]*$`)
	rePercent  = regexp.MustCompile(`^p[1-9]\d?$`)
	reStepWord = regexp.MustCompile(`(?i)^\s*(count|uniq|sum|avg|min|max|p[1-9]\d?|by|every|top|sort|limit)(\W|$)`)
	reEvery    = regexp.MustCompile(`^(\d{1,6})(s|m|h|d)$`)
)

const maxFieldName = 100

func fieldText(name string) string {
	if reField.MatchString(name) && !slices.Contains([]string{"by", "every", "asc", "desc"}, strings.ToLower(name)) {
		return name
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
}

// String writes the steps in their usual form.
func (s Stats) String() string {
	calls := make([]string, len(s.Calls))
	for i, c := range s.Calls {
		calls[i] = c.String()
	}
	out := strings.Join(calls, ", ")
	if len(s.By) > 0 {
		by := make([]string, len(s.By))
		for i, name := range s.By {
			by[i] = fieldText(name)
		}
		out += " by " + strings.Join(by, ", ")
	}
	switch {
	case s.Auto:
		out += " every auto"
	case s.Every > 0:
		out += " every " + everyText(s.Every)
	}
	if s.Sort != "" || s.Asc {
		out += " | sort"
		if s.Sort != "" {
			out += " by " + s.sortText()
		}
		if s.Asc {
			out += " asc"
		}
	}
	if s.Limit > 0 {
		out += " | limit " + strconv.Itoa(s.Limit)
	}
	return out
}

func (s Stats) sortText() string {
	if slices.ContainsFunc(s.Calls, func(c Call) bool { return c.String() == s.Sort }) {
		return s.Sort
	}
	return fieldText(s.Sort)
}

func everyText(d time.Duration) string {
	for _, u := range []struct {
		size time.Duration
		name string
	}{{24 * time.Hour, "d"}, {time.Hour, "h"}, {time.Minute, "m"}} {
		if d%u.size == 0 {
			return strconv.FormatInt(int64(d/u.size), 10) + u.name
		}
	}
	return strconv.FormatInt(int64(d/time.Second), 10) + "s"
}

// splitSteps finds where the steps begin. A | in quotes, in a regular expression or inside a word
// is a part of the search.
func splitSteps(text string) (search, steps string) {
	start := true // of a word
	for i := 0; i < len(text); {
		rest := text[i:]
		r, size := utf8.DecodeRuneInString(rest)
		switch {
		case unicode.IsSpace(r):
			start = true
			i += size
			continue
		case start && r == '-' && len(rest) > 1 && !startsWithSpace(rest[1:]):
			i++
			continue // what follows is still a start
		case start && r == '/' && regexpEnd(rest) > 0:
			i += regexpEnd(rest) + 1
		case r == '"' && (start || strings.IndexByte(":,=", text[i-1]) >= 0):
			_, tail := quoted(rest)
			i += len(rest) - len(tail)
		case r == '|' && !strings.HasPrefix(rest, "||") && (start && beginsStep(rest[1:]) || reStepWord.MatchString(rest[1:])):
			return text[:i], text[i+1:]
		case r == '|':
			for i < len(text) && text[i] == '|' {
				i++
			}
		default:
			i += size
		}
		start = false
	}
	return text, ""
}

// beginsStep tells a step from code with a |: a step begins with a letter.
func beginsStep(s string) bool {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	r, _ := utf8.DecodeRuneInString(s)
	return s == "" || unicode.IsLetter(r)
}

// token is a word, a quoted name or one of the signs ( ) , |.
type token struct {
	text   string
	quoted bool
}

func (t token) is(words ...string) bool {
	return !t.quoted && slices.Contains(words, strings.ToLower(t.text))
}

func tokens(s string) (out []token) {
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if s == "" {
			return out
		}
		switch {
		case s[0] == '"':
			name, rest := quoted(s)
			out, s = append(out, token{name, true}), rest
		case strings.IndexByte("(),|", s[0]) >= 0:
			out, s = append(out, token{text: s[:1]}), s[1:]
		default:
			end := strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(`(),|"`, r) })
			if end < 0 {
				end = len(s)
			}
			out, s = append(out, token{text: s[:end]}), s[end:]
		}
	}
}

// steps reads the text after the first |.
type steps struct {
	list []token
	Stats
	sorted, limited, every bool
}

func (p *steps) peek() token {
	if len(p.list) == 0 {
		return token{text: "|"} // the end of a step
	}
	return p.list[0]
}

func (p *steps) next() token {
	t := p.peek()
	if len(p.list) > 0 {
		p.list = p.list[1:]
	}
	return t
}

func (p *steps) more() bool { return !p.peek().is("|") }

// parseSteps returns nil if there is nothing after | yet.
func parseSteps(text string) (*Stats, error) {
	p := &steps{list: tokens(text)}
	if len(p.list) == 0 {
		return nil, nil
	}
	for len(p.list) > 0 {
		if p.peek().is("|") {
			p.next()
			continue // an empty step
		}
		if err := p.step(); err != nil {
			return nil, err
		}
		if p.more() {
			return nil, &StepError{StepUnknown, p.peek().text}
		}
	}
	if len(p.Calls) == 0 {
		if len(p.By) == 0 && !p.every {
			return nil, &StepError{StepCount, ""}
		}
		p.Calls = []Call{{Fn: Count}}
	}
	if p.Sort != "" && !p.known(p.Sort) {
		return nil, &StepError{StepField, p.Sort}
	}
	return &p.Stats, nil
}

// known reports whether the answer has a column to sort by.
func (p *steps) known(column string) bool {
	return slices.Contains(p.By, column) || slices.ContainsFunc(p.Calls, func(c Call) bool { return c.String() == column })
}

func isFunction(t token) bool {
	return t.is(Count, Uniq, Sum, Avg, Min, Max) || !t.quoted && rePercent.MatchString(strings.ToLower(t.text))
}

func (p *steps) step() error {
	switch t := p.peek(); {
	case isFunction(t):
		if len(p.Calls) > 0 {
			return &StepError{StepTwice, t.text}
		}
		if err := p.calls(); err != nil {
			return err
		}
		return p.groups()
	case t.is("by", "every"):
		return p.groups()
	case t.is("top"):
		p.next()
		if len(p.Calls) > 0 || len(p.By) > 0 || p.limited {
			return &StepError{StepTwice, t.text}
		}
		p.Calls, p.Limit, p.limited = []Call{{Fn: Count}}, defaultTop, true
		if n, err := strconv.Atoi(p.peek().text); err == nil && !p.peek().quoted {
			if n < 1 || n > MaxRows {
				return &StepError{StepValue, p.peek().text}
			}
			p.next()
			p.Limit = n
		}
		if p.peek().is("by") {
			p.next()
		}
		if err := p.names(); err != nil {
			return err
		}
		return p.groups()
	case t.is("sort"):
		p.next()
		if p.sorted {
			return &StepError{StepTwice, t.text}
		}
		p.sorted = true
		return p.order()
	case t.is("limit"):
		p.next()
		if p.limited {
			return &StepError{StepTwice, t.text}
		}
		n := p.next()
		v, err := strconv.Atoi(n.text)
		if err != nil || n.quoted || v < 1 || v > MaxRows {
			return &StepError{StepValue, strings.Trim(n.text, "|")}
		}
		p.Limit, p.limited = v, true
		return nil
	default:
		return &StepError{StepUnknown, t.text}
	}
}

func (p *steps) calls() error {
	for {
		c, err := p.call()
		if err != nil {
			return err
		}
		if slices.Contains(p.Calls, c) {
			return &StepError{StepTwice, c.String()}
		}
		if p.Calls = append(p.Calls, c); len(p.Calls) > maxCalls {
			return &StepError{StepMany, c.String()}
		}
		if !p.peek().is(",") {
			return nil
		}
		p.next()
		if !isFunction(p.peek()) {
			return &StepError{StepUnknown, strings.Trim(p.peek().text, "|")}
		}
	}
}

// call reads p95(duration), and also p95 duration.
func (p *steps) call() (Call, error) {
	c := Call{Fn: strings.ToLower(p.next().text)}
	open := p.peek().is("(")
	if open {
		p.next()
	}
	switch t := p.peek(); {
	case c.Fn == Count && (open && t.is(")") || !open): // no field
	default:
		name, err := p.name()
		if err != nil {
			return c, err
		}
		c.Field = name
	}
	if open {
		if t := p.next(); !t.is(")") {
			return c, &StepError{StepField, strings.Trim(t.text, "|")}
		}
	}
	return c, nil
}

func (p *steps) name() (string, error) {
	t := p.next()
	bad := t.text == "" || len(t.text) > maxFieldName || strings.ContainsAny(t.text, "*\\") || strings.ContainsFunc(t.text, unicode.IsControl)
	if bad || !t.quoted && (t.is("by", "every") || !reField.MatchString(t.text)) {
		return "", &StepError{StepField, strings.Trim(t.text, "|")}
	}
	return t.text, nil
}

func (p *steps) names() error {
	for {
		name, err := p.name()
		if err != nil {
			return err
		}
		if !slices.Contains(p.By, name) {
			p.By = append(p.By, name)
		}
		if len(p.By) > maxBy {
			return &StepError{StepMany, name}
		}
		if !p.peek().is(",") {
			return nil
		}
		p.next()
	}
}

// groups reads "by a, b every 5m" in any order.
func (p *steps) groups() error {
	for p.more() {
		switch t := p.peek(); {
		case t.is("by"):
			p.next()
			if len(p.By) > 0 {
				return &StepError{StepTwice, t.text}
			}
			if err := p.names(); err != nil {
				return err
			}
		case t.is("every"):
			p.next()
			if p.every {
				return &StepError{StepTwice, t.text}
			}
			if err := p.period(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

func (p *steps) period() error {
	p.every = true
	t := p.next()
	if t.is("auto") {
		p.Auto = true
		return nil
	}
	m := reEvery.FindStringSubmatch(strings.ToLower(t.text))
	if m == nil || t.quoted {
		return &StepError{StepValue, strings.Trim(t.text, "|")}
	}
	n, _ := strconv.Atoi(m[1]) // six digits at most
	p.Every = time.Duration(n) * map[string]time.Duration{"s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	if p.Every == 0 || p.Every > 366*24*time.Hour {
		return &StepError{StepValue, t.text}
	}
	return nil
}

// order reads "by p95(duration) desc", every part may be absent.
func (p *steps) order() error {
	if p.peek().is("by") {
		p.next()
		if !p.more() {
			return &StepError{StepField, ""}
		}
	}
	if p.more() && !p.peek().is("asc", "desc") {
		if isFunction(p.peek()) && (p.peek().is(Count) || len(p.list) > 1 && p.list[1].is("(")) {
			c, err := p.call()
			if err != nil {
				return err
			}
			p.Sort = c.String()
		} else {
			name, err := p.name()
			if err != nil {
				return err
			}
			p.Sort = name
		}
	}
	if p.peek().is("asc", "desc") {
		p.Asc = p.next().is("asc")
	}
	return nil
}

// Step returns how long a step of time is and when the first one begins. The steps begin at round
// moments of the clock of the reader, offset is how far it is from UTC.
func (s Stats) Step(from, to time.Time, offset time.Duration) (step time.Duration, start time.Time, err error) {
	step = s.Every
	if s.Auto {
		step = roundStep(to.Sub(from) / autoPoints)
	}
	if step == 0 {
		return 0, from, nil
	}
	if to.Sub(from)/step >= MaxPoints {
		return 0, from, &StepError{StepShort, everyText(step)}
	}
	local := from.Add(offset).UnixNano()
	return step, from.Add(-time.Duration(local % int64(step))), nil
}

// roundStep is the shortest usual step that is not shorter than d.
func roundStep(d time.Duration) time.Duration {
	const day = 24 * time.Hour
	for _, s := range []time.Duration{
		time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute,
		30 * time.Minute, time.Hour, 2 * time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, day,
	} {
		if s >= d {
			return s
		}
	}
	return (d + day - 1).Truncate(day)
}
