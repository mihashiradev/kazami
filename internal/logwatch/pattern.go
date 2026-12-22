// Package logwatch looks for words in the lines of logs while they come in, for the alerts on logs.
// It never reads the store: a line is compared with the rules once, in memory.
package logwatch

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kinds of the parts of a pattern.
const (
	literal = iota
	char    // any character except for a space
	digit
	word // one or more characters that are not spaces
	gap  // one or more spaces
)

type part struct {
	kind int
	text string // of a literal, in lower case
}

// Pattern is a word or a phrase that is looked for in any case and in any place of a line. A star
// stands for one character, after or before a digit for one digit: "5**" is 500 and 502. A star that
// stands alone is any word: "user * not found". A pattern that begins or ends with a digit is not
// found inside of longer words and numbers.
type Pattern struct {
	parts      []part
	head, tail bool // the pattern begins, ends with a digit
}

// reClass is the usual way to write a class of answers of HTTP.
var reClass = regexp.MustCompile(`^[1-5]xx$`)

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func isSpace(r rune) bool { return r == ' ' || r >= '\t' && r <= '\r' && r != '\v' }

// inWord reports whether a character next to a number makes it a part of something longer.
func inWord(r rune) bool {
	return r == '_' || r == '.' || r == ',' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// Compile reads a pattern. It returns nil if there is nothing to look for.
func Compile(text string) *Pattern {
	fields := strings.FieldsFunc(strings.ToLower(text), unicode.IsSpace)
	loose := func(f string) bool { return strings.Trim(f, "*") == "" }
	for len(fields) > 0 && loose(fields[0]) {
		fields = fields[1:]
	}
	for len(fields) > 0 && loose(fields[len(fields)-1]) {
		fields = fields[:len(fields)-1]
	}
	if len(fields) == 0 {
		return nil
	}
	p := &Pattern{}
	for i, f := range fields {
		if i > 0 {
			p.parts = append(p.parts, part{kind: gap})
		}
		if loose(f) {
			p.parts = append(p.parts, part{kind: word})
			continue
		}
		if reClass.MatchString(f) {
			f = f[:1] + "**"
		}
		for f != "" {
			n := strings.IndexByte(f, '*')
			if n != 0 {
				if n < 0 {
					n = len(f)
				}
				p.parts, f = append(p.parts, part{literal, f[:n]}), f[n:]
				continue
			}
			rest := strings.TrimLeft(f, "*")
			next, _ := utf8.DecodeRuneInString(rest)
			if len(p.parts) > 0 && p.parts[len(p.parts)-1].kind == literal {
				next, _ = utf8.DecodeLastRuneInString(p.parts[len(p.parts)-1].text)
			}
			kind := char
			if isDigit(next) {
				kind = digit
			}
			for range len(f) - len(rest) {
				p.parts = append(p.parts, part{kind: kind})
			}
			f = rest
		}
	}
	number := func(x part, edge func(string) (rune, int)) bool {
		r, _ := edge(x.text)
		return x.kind == digit || x.kind == literal && isDigit(r)
	}
	p.head = number(p.parts[0], utf8.DecodeRuneInString)
	p.tail = number(p.parts[len(p.parts)-1], utf8.DecodeLastRuneInString)
	return p
}

// In looks for the pattern in a text in lower case.
func (p *Pattern) In(low string) bool {
	if first := p.parts[0]; first.kind == literal {
		for from := 0; ; from++ {
			i := strings.Index(low[from:], first.text)
			if i < 0 {
				return false
			}
			if from += i; p.at(low, from) {
				return true
			}
		}
	}
	for i := range low {
		if p.at(low, i) {
			return true
		}
	}
	return false
}

func (p *Pattern) at(s string, i int) bool {
	if p.head && i > 0 {
		if r, _ := utf8.DecodeLastRuneInString(s[:i]); inWord(r) {
			return false
		}
	}
	s = s[i:]
	for _, x := range p.parts {
		if x.kind == literal {
			rest, ok := strings.CutPrefix(s, x.text)
			if !ok {
				return false
			}
			s = rest
			continue
		}
		r, size := utf8.DecodeRuneInString(s)
		if size == 0 || isSpace(r) != (x.kind == gap) || x.kind == digit && !isDigit(r) {
			return false
		}
		switch x.kind {
		case gap:
			s = strings.TrimLeftFunc(s, isSpace)
		case word:
			s = strings.TrimLeftFunc(s, func(r rune) bool { return !isSpace(r) })
		default:
			s = s[size:]
		}
	}
	if !p.tail {
		return true
	}
	s = strings.TrimLeft(s, ".,")
	r, size := utf8.DecodeRuneInString(s)
	return size == 0 || !inWord(r)
}

// expr writes the pattern as a regular expression that finds the same.
func (p *Pattern) expr() string {
	var b strings.Builder
	if p.head {
		b.WriteString(`(?:^|[^\pL\pN_.,])`)
	}
	for _, x := range p.parts {
		switch x.kind {
		case literal:
			b.WriteString(strings.ReplaceAll(regexp.QuoteMeta(x.text), "/", `\/`))
		case char:
			b.WriteString(`\S`)
		case digit:
			b.WriteString(`\d`)
		case word:
			b.WriteString(`\S+`)
		case gap:
			b.WriteString(`\s+`)
		}
	}
	if p.tail {
		b.WriteString(`[.,]*(?:$|[^\pL\pN_.,])`)
	}
	return b.String()
}

// search writes patterns in the language of the search in logs, see logs.Parse.
func search(list []*Pattern) string {
	parts := make([]string, len(list))
	for i, p := range list {
		parts[i] = p.expr()
	}
	return "/(?i)" + strings.Join(parts, "|") + "/"
}
