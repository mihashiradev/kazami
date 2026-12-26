package logs

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/store/vlog"
)

// The language of the search: words, "phrases", prefix*, *part, -without, field:a,b, field:>=5 and
// /regexp/. Steps that count the found lines may follow after |.
// Words are looked up in the index of the engine, which knows only whole words with their case.
// So a word is searched in several spellings: as typed, in lower case, Capitalized and in UPPER case.

const (
	maxTerms     = 50
	maxSpellings = 64
)

// Fields that can be written in a query and their names in the storage.
var queryFields = map[string]string{
	"level": Level, "type": Type, "host": Host, "name": Name, "container": Name, "service": Name,
	"project": Project, "trace_id": fieldTrace, "span_id": fieldSpan,
}

// ErrTerms means that a query is too long.
var ErrTerms = fmt.Errorf("a query may have at most %d parts", maxTerms)

// RegexpError is a mistake in a regular expression.
type RegexpError struct {
	Text  string // of the expression
	Cause error
}

func (e *RegexpError) Error() string {
	return fmt.Sprintf("bad regular expression /%s/: %v", e.Text, e.Cause)
}

func (e *RegexpError) Unwrap() error { return e.Cause }

// Kinds of terms.
const (
	Word   = "word"
	Prefix = "prefix"
	Part   = "part"
	Regexp = "regexp"
)

// Term is a condition on the text of a line.
type Term struct {
	Kind string `json:"kind" enum:"word,prefix,part,regexp"`
	// Any are the spellings, any of them fits. A part and a regular expression have one.
	Any []string `json:"any" description:"Spellings, any of them fits; a part is found in any case"`
	Not bool     `json:"-"`
}

// Values is a condition on a field.
type Values struct {
	Field string
	Any   []string
	Not   bool
}

// Expr is a parsed query.
type Expr struct {
	Terms  []Term
	Fields []Values
	Conds  []Cond
	Stats  *Stats // nil if nothing is counted
}

// Marks lists what to highlight in the lines.
func (x Expr) Marks() []Term {
	out := []Term{}
	for _, t := range x.Terms {
		if !t.Not {
			out = append(out, t)
		}
	}
	for _, c := range x.Conds {
		if c.Op == opLoose && !c.Not {
			out = append(out, Term{Kind: Word, Any: spellings(c.Text)})
		}
	}
	return out
}

// Parse reads a query. Any text is a query, except for wrong regular expressions and steps.
func Parse(text string) (Expr, error) {
	rest, after := splitSteps(strings.ToValidUTF8(text, "�"))
	x, err := parseSearch(rest)
	if err == nil {
		x.Stats, err = parseSteps(after)
	}
	return x, err
}

func parseSearch(rest string) (Expr, error) {
	var x Expr
	for {
		rest = strings.TrimLeftFunc(rest, unicode.IsSpace)
		if rest == "" {
			return x, nil
		}
		if len(x.Terms)+len(x.Fields)+len(x.Conds) >= maxTerms {
			return x, ErrTerms
		}
		not := false
		if len(rest) > 1 && rest[0] == '-' && !startsWithSpace(rest[1:]) {
			not, rest = true, rest[1:]
		}
		switch {
		case rest[0] == '"':
			phrase, tail := quoted(rest)
			kind := Word
			if strings.HasPrefix(tail, "*") {
				kind, tail = Prefix, tail[1:]
			}
			rest = tail
			if strings.TrimSpace(phrase) != "" {
				x.Terms = append(x.Terms, Term{Kind: kind, Any: spellings(phrase), Not: not})
			}
		case rest[0] == '/' && regexpEnd(rest) > 0:
			end := regexpEnd(rest)
			re := rest[1:end]
			rest = rest[end+1:]
			if _, err := regexp.Compile(re); err != nil {
				var bad interface{ Error() string } = err
				return x, &RegexpError{re, errors.New(strings.TrimPrefix(bad.Error(), "error parsing regexp: "))}
			}
			x.Terms = append(x.Terms, Term{Kind: Regexp, Any: []string{re}, Not: not})
		default:
			if c, tail, ok := condition(rest); ok && builtin(c.Field) == "" || ok && c.Field == Message && c.Op == opEqual {
				c.Not = not
				x.Conds, rest = append(x.Conds, c), tail
				continue
			}
			var word string
			word, rest = nextWord(rest)
			if key, value, ok := strings.Cut(word, ":"); ok && value != "" && queryFields[strings.ToLower(key)] != "" {
				if list := splitValues(strings.TrimPrefix(value, "=")); len(list) > 0 {
					x.Fields = append(x.Fields, Values{queryFields[strings.ToLower(key)], list, not})
				}
				continue
			}
			if t, ok := termOf(word); ok {
				t.Not = not
				x.Terms = append(x.Terms, t)
			}
		}
	}
}

// Rename changes the values of the conditions on fields that have a place in the storage, like
// host:a,b. An empty answer removes the condition. The rest of the text stays as it was written,
// and so do the conditions with a minus.
func Rename(text string, fn func(field, value string) string) string {
	search, after := splitSteps(text)
	steps := text[len(search):]
	var out strings.Builder
	changed := false
	for rest := search; rest != ""; {
		space := rest[:len(rest)-len(strings.TrimLeftFunc(rest, unicode.IsSpace))]
		if rest = rest[len(space):]; rest == "" {
			break
		}
		body := rest
		not := len(rest) > 1 && rest[0] == '-' && !startsWithSpace(rest[1:])
		if not {
			body = rest[1:]
		}
		piece, tail := "", ""
		switch {
		case body[0] == '"':
			_, tail = quoted(body)
		case body[0] == '/' && regexpEnd(body) > 0:
			tail = body[regexpEnd(body)+1:]
		default:
			if c, t, ok := condition(body); ok && builtin(c.Field) == "" || ok && c.Field == Message && c.Op == opEqual {
				tail = t
				break
			}
			var word string
			word, tail = nextWord(body)
			key, value, ok := strings.Cut(word, ":")
			field := queryFields[strings.ToLower(key)]
			if !ok || not || field == "" {
				break
			}
			was := splitValues(strings.TrimPrefix(value, "="))
			now := make([]string, 0, len(was))
			for _, v := range was {
				now = append(now, fn(field, v))
			}
			if slices.Equal(was, now) {
				break
			}
			changed = true
			if slices.Contains(now, "") {
				rest = tail
				continue
			}
			for i, v := range now {
				if strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || r == ',' }) {
					now[i] = `"` + v + `"`
				}
			}
			piece = key + ":" + strings.Join(now, ",")
		}
		if piece == "" {
			piece = rest[:len(rest)-len(tail)]
		}
		out.WriteString(space + piece)
		rest = tail
	}
	if !changed {
		return text
	}
	if after == "" {
		return strings.TrimSpace(out.String())
	}
	return strings.TrimSpace(strings.TrimSpace(out.String()) + " " + strings.TrimSpace(steps))
}

func startsWithSpace(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsSpace(r)
}

// nextWord reads up to a space that is not in quotes, so host:"a b" is one word.
func nextWord(s string) (word, rest string) {
	open := false
	for i, r := range s {
		switch {
		case r == '"' && i > 0 && (open || s[i-1] == ':' || s[i-1] == ',' || s[i-1] == '='):
			open = !open
		case unicode.IsSpace(r) && !open:
			return s[:i], s[i:]
		}
	}
	if open { // the quote was not closed, so it was not a quote
		if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

func splitValues(s string) (out []string) {
	add := func(v string) {
		if v = strings.Trim(v, `"`); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	open, from := false, 0
	for i := range len(s) {
		switch {
		case s[i] == '"':
			open = !open
		case s[i] == ',' && !open:
			add(s[from:i])
			from = i + 1
		}
	}
	add(s[from:])
	return out
}

// quoted reads a phrase. A quote that is never closed ends at the end of the query: this is how
// a query looks while it is being typed.
func quoted(s string) (phrase, rest string) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\'):
			i++
			b.WriteByte(s[i])
		case s[i] == '"':
			return b.String(), s[i+1:]
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String(), ""
}

// regexpEnd finds the slash that ends an expression, 0 if this is not one: /api/cart is a word.
func regexpEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '/':
			if i > 1 && (i+1 == len(s) || startsWithSpace(s[i+1:])) {
				return i
			}
			return 0
		}
	}
	return 0
}

func termOf(word string) (Term, bool) {
	body := strings.Trim(word, "*")
	if body == "" {
		return Term{}, false
	}
	switch {
	case strings.HasPrefix(word, "*"):
		return Term{Kind: Part, Any: []string{body}}, true
	case strings.HasSuffix(word, "*"):
		return Term{Kind: Prefix, Any: spellings(body)}, true
	}
	return Term{Kind: Word, Any: spellings(body)}, true
}

// spellings lists how a word may be written: in four cases, and with "е" and "ё", which mean the same.
func spellings(s string) []string {
	cases := func(s string) []string {
		low := strings.ToLower(s)
		first, size := utf8.DecodeRuneInString(low)
		return []string{s, low, string(unicode.ToUpper(first)) + low[size:], strings.ToUpper(s)}
	}
	unique := func(list []string) []string {
		var out []string
		for _, v := range list {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		return out
	}
	all := unique(cases(s))
	n := 0
	for _, r := range s {
		if strings.ContainsRune("еёЕЁ", r) {
			n++
		}
	}
	if n == 0 {
		return all
	}
	if n > 6 || len(all)<<n > maxSpellings {
		plain := strings.NewReplacer("ё", "е", "Ё", "Е").Replace(s)
		return unique(append(all, cases(plain)...))
	}
	var out []string
	for _, v := range all {
		out = append(out, yo(v)...)
	}
	return unique(out)
}

// yo lists all ways to choose between "е" and "ё" in a word.
func yo(s string) []string {
	out := []string{""}
	for _, r := range s {
		options := string(r)
		switch r {
		case 'е', 'ё':
			options = "её"
		case 'Е', 'Ё':
			options = "ЕЁ"
		}
		next := make([]string, 0, len(out)*2)
		for _, head := range out {
			for _, o := range options {
				next = append(next, head+string(o))
			}
		}
		out = next
	}
	return out
}

// quote makes a literal of the language of the engine. Nothing that people type gets there in
// any other way.
func quote(s string) string { return vlog.Quote(s) }

func quoteAll(list []string) string { return vlog.QuoteAll(list) }

// logsQL translates a term into the language of the engine.
func (t Term) logsQL() string {
	var out string
	switch t.Kind {
	case Part:
		re := regexp.QuoteMeta(t.Any[0])
		re = regexp.MustCompile("[еёЕЁ]").ReplaceAllString(re, "[её]")
		out = "~" + quote("(?i)"+re)
	case Regexp:
		out = "~" + quote(t.Any[0])
	default:
		parts := make([]string, len(t.Any))
		for i, v := range t.Any {
			parts[i] = quote(v)
			if t.Kind == Prefix {
				parts[i] += "*"
			}
		}
		out = "(" + strings.Join(parts, " or ") + ")"
	}
	if t.Not {
		return "!" + out
	}
	return out
}

func (v Values) logsQL() string {
	out := v.Field + ":in(" + quoteAll(v.Any) + ")"
	if v.Field == fieldTrace || v.Field == fieldSpan { // many programs only write it in the text
		for _, one := range v.Any {
			out += " or " + quote(one)
		}
		out = "(" + out + ")"
	}
	if v.Not {
		return "!" + out
	}
	return out
}
