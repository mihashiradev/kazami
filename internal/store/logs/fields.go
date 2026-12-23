package logs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
)

// Fields of a line are its attributes and what its text holds: JSON, key=value pairs or parts that
// a pattern names. The text is read when a query runs, so this works for old lines too.
//
// Reading the text is slow, so a query first leaves only the lines that may have the field: its
// name is a word of the text or the source has a pattern with it.

// Ways to compare a field.
const (
	opLoose  = "" // field:value may also be a text in the line
	opEqual  = "="
	opAbove  = ">"
	opFrom   = ">="
	opBelow  = "<"
	opUpTo   = "<="
	opPrefix = "prefix"
	opPart   = "part"
	opAny    = "any" // the line has the field
)

// Cond is a condition on a field of a line.
type Cond struct {
	Field string
	Op    string
	Any   []string
	Num   float64
	Text  string // the whole word, for opLoose
	Not   bool
}

func (c Cond) numeric() bool {
	return slices.Contains([]string{opAbove, opFrom, opBelow, opUpTo}, c.Op)
}

const (
	// internal begins the names of fields that exist only inside a query.
	internal   = "kz_x"
	fromJSON   = internal + "j."
	fromPairs  = internal + "l."
	fromModel  = internal + "p"
	projectVar = internal + "project"

	maxPattern       = 1000
	maxPatternFields = 20
)

var (
	reCond   = regexp.MustCompile(`^(@?[\p{L}_][\p{L}\p{N}_.\-/]*):(>=|<=|>|<|=)?`)
	reNumber = regexp.MustCompile(`^[-+]?(\d+\.?\d*|\.\d+)$`)
	// plainText has no signs that JSON may write in another way.
	plainText = regexp.MustCompile(`^[A-Za-z0-9_ ./:@?=,;()+*#%$!|~^{}\[\]-]+$`)
	reWord    = regexp.MustCompile(`[A-Za-z0-9_]+`)
)

// condition reads a condition on a field that is not one of the usual ones. ok is false if this is
// just a text with a colon.
func condition(s string) (c Cond, rest string, ok bool) {
	m := reCond.FindStringSubmatch(s)
	if m == nil || len(m[1]) > maxFieldName {
		return c, s, false
	}
	c.Field, c.Op = m[1], m[2]
	whole, _ := nextWord(s)
	rest = s[len(m[0]):]
	if rest == "" || startsWithSpace(rest) || c.Op == opLoose && strings.HasPrefix(rest, "//") { // an address
		return c, s, false
	}
	for {
		var v string
		if rest != "" && rest[0] == '"' {
			v, rest = quoted(rest)
		} else {
			end := strings.IndexFunc(rest, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
			if end < 0 {
				end = len(rest)
			}
			v, rest = rest[:end], rest[end:]
		}
		if v != "" && !slices.Contains(c.Any, v) {
			c.Any = append(c.Any, v)
		}
		if !strings.HasPrefix(rest, ",") {
			break
		}
		rest = rest[1:]
	}
	if len(c.Any) == 0 {
		return c, s, false
	}
	one := c.Any[0]
	switch {
	case c.Op == opLoose && len(c.Any) == 1 && one == "*":
		c.Op = opAny
	case c.numeric():
		n, good := number(one)
		if !good || len(c.Any) > 1 {
			return c, s, false
		}
		c.Num = n
	case c.Op == opLoose && len(c.Any) == 1 && strings.Trim(one, "*") != "" && strings.HasPrefix(one, "*"):
		c.Op, c.Any = opPart, []string{strings.Trim(one, "*")}
	case c.Op == opLoose && len(c.Any) == 1 && strings.Trim(one, "*") != "" && strings.HasSuffix(one, "*"):
		c.Op, c.Any = opPrefix, []string{strings.Trim(one, "*")}
	case c.Op == opLoose:
		c.Text = strings.Trim(whole, "*")
	}
	return c, rest, true
}

// Sizes as the engine reads them.
var sizes = map[string]float64{"B": 1, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40}

var reSize = regexp.MustCompile(`^([-+]?(?:\d+\.?\d*|\.\d+))([KMGT]i?B|B)$`)

// Units of values.
const (
	NoUnit = ""
	Nanos  = "ns"
	Bytes  = "bytes"
)

// unitOf tells what the engine makes of a value like 12ms or 3KB.
func unitOf(v string) string {
	switch {
	case v == "" || reNumber.MatchString(v):
		return NoUnit
	case reSize.MatchString(v):
		return Bytes
	}
	if _, err := time.ParseDuration(v); err == nil {
		return Nanos
	}
	return NoUnit
}

// number reads 500, 1.5s and 10MB in the units of the engine: nanoseconds and bytes.
func number(s string) (float64, bool) {
	if reNumber.MatchString(s) {
		n, err := strconv.ParseFloat(s, 64)
		return n, err == nil
	}
	if m := reSize.FindStringSubmatch(s); m != nil {
		n, err := strconv.ParseFloat(m[1], 64)
		return n * sizes[m[2]], err == nil
	}
	d, err := time.ParseDuration(s)
	return float64(d), err == nil
}

// Pattern names parts of the lines of a source: <ip> - "<method> <path>" <status>. <_> is a part
// without a name.
type Pattern struct {
	Type, Name string // of the source
	Text       string
}

// Mistakes in patterns.
var (
	ErrPatternLong   = errors.New("the pattern is too long")
	ErrPatternFields = errors.New("the pattern names no parts or too many of them")
	ErrPatternNear   = errors.New("two parts of the pattern have nothing between them")
	ErrPatternName   = errors.New("a name in the pattern is not good")
)

type piece struct {
	before string // the text in front of the part
	field  string // empty for <_> and for the text at the end
	last   bool   // no part follows the text
}

var rePart = regexp.MustCompile(`<(_|[\p{L}_][\p{L}\p{N}_.\-]*)>`)

func (p Pattern) pieces() (out []piece) {
	at := 0
	for _, m := range rePart.FindAllStringSubmatchIndex(p.Text, -1) {
		name := p.Text[m[2]:m[3]]
		if name == "_" {
			name = ""
		}
		out = append(out, piece{before: p.Text[at:m[0]], field: name})
		at = m[1]
	}
	if at < len(p.Text) {
		out = append(out, piece{before: p.Text[at:], last: true})
	}
	return out
}

// Fields lists the names in a pattern.
func (p Pattern) Fields() (out []string) {
	for _, one := range p.pieces() {
		if one.field != "" {
			out = append(out, one.field)
		}
	}
	return out
}

// Check reports what is wrong with a pattern.
func (p Pattern) Check() error {
	if len(p.Text) > maxPattern || strings.ContainsFunc(p.Text, func(r rune) bool { return unicode.IsControl(r) && r != '\t' }) {
		return ErrPatternLong
	}
	names := p.Fields()
	if len(names) == 0 || len(names) > maxPatternFields {
		return ErrPatternFields
	}
	for i, name := range names {
		if slices.Contains(names[:i], name) || builtin(name) != "" || len(name) > maxFieldName {
			return ErrPatternName
		}
	}
	for i, one := range p.pieces() {
		if i > 0 && one.before == "" {
			return ErrPatternNear
		}
	}
	return nil
}

// logsQL reads the wanted parts; name gives a part its name in the query, empty if it is not
// wanted. A line without the texts of the pattern is left alone.
func (p Pattern) logsQL(name func(field string) string) string {
	var text strings.Builder
	cond := []string{Type + ":=" + quote(p.Type), Name + ":=" + quote(p.Name)}
	for _, one := range p.pieces() {
		text.WriteString(html.EscapeString(one.before))
		if len(strings.TrimSpace(one.before)) > 0 {
			cond = append(cond, fieldMessage+":*"+quote(one.before)+"*")
		}
		if one.last {
			continue
		}
		as := "_"
		if one.field != "" {
			if v := name(one.field); v != "" {
				as = v
			}
		}
		text.WriteString("<" + as + ">")
	}
	return "extract if (" + strings.Join(cond, " ") + ") " + quote(text.String()) + " keep_original_fields"
}

// builtin returns the name of a usual field in the storage, empty for fields of lines. @name is
// always a field of a line.
func builtin(name string) string {
	if name == Message {
		return fieldMessage
	}
	return queryFields[strings.ToLower(name)]
}

// field is a field of lines that a query needs.
type field struct {
	name    string // as people write it
	numeric bool
	model   bool // some pattern has it
}

func (f field) raw() string { return strings.TrimPrefix(f.name, "@") }

// reading is how a query reads the fields.
type reading struct {
	fields   []*field
	patterns []Pattern
	project  string
	named    bool // the query needs the project
}

func (r *reading) need(name string, numeric bool) int {
	i := slices.IndexFunc(r.fields, func(f *field) bool { return f.name == name })
	if i < 0 {
		i = len(r.fields)
		f := &field{name: name}
		f.model = slices.ContainsFunc(r.patterns, func(p Pattern) bool { return slices.Contains(p.Fields(), f.raw()) })
		r.fields = append(r.fields, f)
	}
	r.fields[i].numeric = r.fields[i].numeric || numeric
	return i
}

func textVar(i int) string   { return internal + "f" + strconv.Itoa(i) }
func numberVar(i int) string { return internal + "n" + strconv.Itoa(i) }
func modelVar(i int) string  { return fromModel + strconv.Itoa(i) }

// text is where a condition or a function finds a field.
func (r *reading) text(name string) string {
	if b := builtin(name); b != "" {
		if b == Project { // it is a store, so its lines do not know it
			r.named = true
			return projectVar
		}
		return b
	}
	return textVar(r.need(name, false))
}

// sources is a condition on the sources whose patterns have a field.
func (r *reading) sources(f *field) string {
	var out []string
	for _, p := range r.patterns {
		if slices.Contains(p.Fields(), f.raw()) {
			out = append(out, "("+Type+":="+quote(p.Type)+" "+Name+":="+quote(p.Name)+")")
		}
	}
	return strings.Join(out, " or ")
}

// may leaves the lines that may have a field. words are more words that they must have then.
func (r *reading) may(name string, words ...string) string {
	f := r.fields[r.need(name, false)]
	raw := f.raw()
	key := raw[strings.LastIndexByte(raw, '.')+1:]
	if key == "" {
		key = raw
	}
	text := []string{quote(key)}
	for _, w := range words {
		text = append(text, quote(w))
	}
	out := []string{"(" + strings.Join(text, " ") + ")"}
	if raw == f.name { // otherwise the attribute has the name of a usual field
		out = append(out, quote(raw)+":*")
	}
	if f.model {
		out = append(out, r.sources(f))
	}
	return "(" + strings.Join(out, " or ") + ")"
}

// before is the part of a condition that the index can answer.
func (c Cond) before(r *reading) string {
	var words []string
	if (c.Op == opLoose || c.Op == opEqual || c.Op == opPrefix) && len(c.Any) == 1 && plainText.MatchString(c.Any[0]) {
		words = reWord.FindAllString(c.Any[0], -1)
		switch {
		case c.Op == opLoose: // any case fits
			words = slices.DeleteFunc(words, func(w string) bool { return strings.ToLower(w) != strings.ToUpper(w) })
		case c.Op == opPrefix && len(words) > 0:
			words = words[:len(words)-1] // it goes on
		}
	}
	out := r.may(c.Field, words...)
	if c.Op == opLoose {
		out = "(" + out + " or " + Term{Kind: Word, Any: spellings(c.Text)}.logsQL() + ")"
	}
	return out
}

// after checks the field itself.
func (c Cond) after(r *reading) string {
	i := r.need(c.Field, c.numeric())
	var out string
	switch c.Op {
	case opLoose:
		var words []string
		for _, v := range c.Any {
			words = append(words, spellings(v)...)
		}
		out = "(" + textVar(i) + ":in(" + quoteAll(words) + ") or " + Term{Kind: Word, Any: spellings(c.Text)}.logsQL() + ")"
	case opEqual:
		out = textVar(i) + ":in(" + quoteAll(c.Any) + ")"
	case opAny:
		out = textVar(i) + ":*"
	case opPrefix:
		out = textVar(i) + ":=" + quote(c.Any[0]) + "*"
	case opPart:
		out = textVar(i) + ":~" + quote("(?i)"+regexp.QuoteMeta(c.Any[0]))
	default:
		out = numberVar(i) + ":" + c.Op + strconv.FormatFloat(c.Num, 'f', -1, 64)
	}
	if c.Not {
		return "!" + out
	}
	return out
}

// pipes read the fields of the lines that are left.
func (r *reading) pipes() string {
	var b strings.Builder
	if r.named {
		b.WriteString(" | format " + quote(html.EscapeString(r.project)) + " as " + projectVar)
	}
	if len(r.fields) == 0 {
		return b.String()
	}
	names := make([]string, len(r.fields))
	for i, f := range r.fields {
		names[i] = quote(f.raw())
	}
	list := strings.Join(names, ",")
	b.WriteString(" | unpack_json fields (" + list + ") result_prefix " + quote(fromJSON))
	b.WriteString(" | unpack_logfmt if (!" + fieldMessage + `:="{"*) fields (` + list + ") result_prefix " + quote(fromPairs))
	for _, p := range r.patterns {
		wanted := func(name string) string {
			for i, f := range r.fields {
				if f.raw() == name {
					return modelVar(i)
				}
			}
			return ""
		}
		if slices.ContainsFunc(p.Fields(), func(name string) bool { return wanted(name) != "" }) {
			b.WriteString(" | " + p.logsQL(wanted))
		}
	}
	for i, f := range r.fields {
		var from []string
		if f.model {
			from = append(from, modelVar(i))
		}
		if f.raw() == f.name {
			from = append(from, quote(f.name))
		}
		from = append(from, quote(fromJSON+f.raw()), quote(fromPairs+f.raw()))
		b.WriteString(" | coalesce(" + strings.Join(from, ",") + ") as " + textVar(i))
		if f.numeric {
			b.WriteString(" | math " + textVar(i) + " as " + numberVar(i))
		}
	}
	return b.String()
}

// Where a field comes from.
const (
	FromAttr    = "attribute"
	FromText    = "text" // JSON or key=value
	FromPattern = "pattern"
)

// FieldInfo describes a field of the newest lines.
type FieldInfo struct {
	Name    string // as it is written in a query
	From    string
	Number  bool   // all values are numbers
	Example string // the newest value
	Lines   int    // that have it
}

const (
	sampleLines = 500
	sampleMark  = internal + "m."
	maxFields   = 200
	maxExample  = 100
)

var rePairName = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_.\-]*$`)

// Fields lists the fields of the newest lines that fit a filter.
func (e *Engine) Fields(ctx context.Context, s *Store, f Filter) ([]FieldInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	query := fmt.Sprintf(`%s | sort by (_time desc) limit %d | unpack_json result_prefix %s | unpack_logfmt if (!%s:="{"*) result_prefix %s`,
		f.logsQL(""), sampleLines, quote(fromJSON), fieldMessage, quote(fromPairs))
	for _, p := range f.Patterns {
		query += " | " + p.logsQL(func(name string) string { return sampleMark + name })
	}
	found := map[string]*FieldInfo{}
	err := e.run(ctx, s, query, f.From, f.To, func(_ int, _ func(string) []string, all []logstorage.BlockColumn) {
		for _, c := range all {
			name, from := fieldOf(c.Name)
			if name == "" {
				continue
			}
			for _, v := range c.Values {
				if v == "" {
					continue
				}
				one := found[name]
				if one == nil {
					one = &FieldInfo{Name: name, From: from, Number: true, Example: strings.Clone(v[:min(len(v), maxExample)])}
					found[name] = one
				}
				_, number := number(v)
				one.Number = one.Number && number
				one.Lines++
			}
		}
	})
	out := make([]FieldInfo, 0, len(found))
	for _, one := range found {
		one.Example = strings.ToValidUTF8(one.Example, "")
		out = append(out, *one)
	}
	slices.SortFunc(out, func(a, b FieldInfo) int {
		return cmp.Or(cmp.Compare(b.Lines, a.Lines), strings.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), maxFields)], err
}

// fieldOf tells which field a column of the sample is, "" if it is none.
func fieldOf(column string) (name, from string) {
	name, from = column, FromAttr
	switch {
	case strings.HasPrefix(column, fromJSON):
		name, from = column[len(fromJSON):], FromText
	case strings.HasPrefix(column, fromPairs):
		if name, from = column[len(fromPairs):], FromText; !rePairName.MatchString(name) {
			return "", "" // the text only looks like key=value
		}
	case strings.HasPrefix(column, sampleMark):
		return strings.Clone(column[len(sampleMark):]), FromPattern
	case strings.HasPrefix(column, internal), Reserved(column):
		return "", ""
	}
	if name == "" || len(name) > maxFieldName || strings.ContainsAny(name, "*\\") || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ""
	}
	if builtin(name) != "" {
		name = "@" + name
	}
	return strings.Clone(name), from
}
