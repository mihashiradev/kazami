package traces

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/store/vlog"
)

// Cond is a condition on a field or an attribute of a span.
type Cond struct {
	Field string
	Op    string // =, >, >=, < or <=
	Value string // * at the end means any text, * alone means that there is a value
	Not   bool
	Exact bool // * is a letter like the others
}

const maxConds = 20

// Errors of a query.
var (
	ErrConds = errors.New("too many conditions")
	// ErrValue means that a condition compares something that is not a number or a duration.
	ErrValue = errors.New("the value is not a number")
)

// Parse reads conditions like http.route:/cart -status:error duration:>500ms "GET /cart". A word alone is
// a part of the name of a span.
func Parse(text string) ([]Cond, error) {
	var out []Cond
	for _, word := range split(text) {
		c := Cond{Op: "="}
		if len(word) > 1 && word[0] == '-' {
			c.Not, word = true, word[1:]
		}
		field, value, ok := cutField(word)
		if !ok {
			c.Value = unquote(word)
		} else {
			c.Field = unquote(field)
			for _, op := range []string{">=", "<=", ">", "<", "="} {
				if rest, found := strings.CutPrefix(value, op); found {
					c.Op, value = op, rest
					break
				}
			}
			c.Value = unquote(value)
		}
		if c.Value == "" {
			continue // it is still being typed
		}
		if c.Op != "=" {
			if _, ok := number(c); !ok {
				return nil, ErrValue
			}
		}
		if out = append(out, c); len(out) > maxConds {
			return nil, ErrConds
		}
	}
	return out, nil
}

// split divides a text into words, quotes keep spaces.
func split(text string) (out []string) {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case quoted && c == '\\' && i+1 < len(text):
			b.WriteByte(c)
			i++
			b.WriteByte(text[i])
		case c == '"':
			quoted = !quoted
			b.WriteByte(c)
		case !quoted && (c == ' ' || c == '\t' || c == '\n' || c == '\r'):
			if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
		default:
			b.WriteByte(c)
		}
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

// cutField finds the sign between a name and a value. "/a:b" and "http://x" are words, not conditions.
func cutField(word string) (field, value string, ok bool) {
	quoted := false
	for i := 0; i < len(word); i++ {
		switch c := word[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == ':' || c == '=':
			field, value = word[:i], word[i+1:]
			return field, value, field != "" && !strings.HasPrefix(value, "//")
		case c == '/' || c == ' ':
			return "", "", false
		}
	}
	return "", "", false
}

func unquote(s string) string {
	if !strings.Contains(s, `"`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		} else if s[i] == '"' {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// number reads the value of a comparison. A duration of a span is in nanoseconds in the store.
func number(c Cond) (string, bool) {
	if c.Field == fieldDuration {
		if d, err := time.ParseDuration(c.Value); err == nil {
			return strconv.FormatInt(int64(d), 10), true
		}
		ms, err := strconv.ParseFloat(c.Value, 64)
		if err != nil || ms < 0 || ms > 1e12 {
			return "", false
		}
		return strconv.FormatInt(int64(ms*float64(time.Millisecond)), 10), true
	}
	v, err := strconv.ParseFloat(c.Value, 64)
	if err != nil || v != v || v > 1e300 || v < -1e300 { //nolint:gocritic // NaN is not equal to itself
		return "", false
	}
	return strconv.FormatFloat(v, 'f', -1, 64), true
}

// known are the fields of the hub that a condition may name.
var known = []string{fieldTrace, fieldSpan, fieldParent, fieldService, fieldNamespace, fieldName, fieldKind, fieldStatus, fieldMessage, fieldDuration, fieldHost, fieldContainer, fieldScope}

func (c Cond) logsQL() string {
	var out string
	if c.Field == "" {
		out = vlog.Quote(fieldName) + ":~" + vlog.Quote("(?i)"+escape(c.Value))
	} else {
		fields := []string{c.Field}
		if !slices.Contains(known, c.Field) && !strings.HasPrefix(c.Field, resourcePrefix) {
			fields = append(fields, resourcePrefix+c.Field)
			if Reserved(c.Field) {
				fields = append(fields, attrPrefix+c.Field)
			}
		}
		parts := make([]string, len(fields))
		for i, name := range fields {
			parts[i] = vlog.Quote(name) + ":" + c.match()
		}
		out = "(" + strings.Join(parts, " or ") + ")"
	}
	if c.Not {
		return "!" + out
	}
	return out
}

func (c Cond) match() string {
	if c.Op != "=" {
		n, _ := number(c) // Parse has checked it
		return c.Op + n
	}
	if c.Exact {
		return "=" + vlog.Quote(c.Value)
	}
	if c.Value == "*" {
		return "*"
	}
	if head, ok := strings.CutSuffix(c.Value, "*"); ok {
		return "=" + vlog.Quote(head) + "*"
	}
	if c.Field == fieldDuration {
		if n, ok := number(c); ok {
			return "=" + vlog.Quote(n)
		}
	}
	return "=" + vlog.Quote(c.Value)
}

func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\.+*?()|[]{}^$`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
