package dashboards

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	varAll    = "all"
	varWindow = "window" // the window of rate, for every query
	varRange  = "range"  // the whole period on the screen; a variable of the dashboard may have this name
	maxValue  = 300
	minWindow = 5 * time.Minute
)

var (
	// $name, or ${name} before a letter
	reVar  = regexp.MustCompile(`^\$(?:([a-zA-Z_][a-zA-Z0-9_]*)|\{([a-zA-Z_][a-zA-Z0-9_]*)\})`)
	reWord = regexp.MustCompile(`^([a-zA-Z_:][a-zA-Z0-9_:]*|[0-9]+(\.[0-9]+)?(ms|[smhdwy])?)$`)
)

func badValue(name string) error { return apperr.Field("vars."+name, "err.value") }

// withPeriod adds the variables that every query has.
func withPeriod(vars map[string]string, window, period time.Duration) map[string]string {
	text := func(d time.Duration) string { return fmt.Sprintf("%ds", int64(d.Seconds())) }
	out := map[string]string{varRange: text(period)}
	maps.Copy(out, vars)
	out[varWindow] = text(window)
	return out
}

// substitute puts the values of variables into a query. A value comes from the address of a page,
// so it can never leave the string where the variable is: in =~"$host" it is matched as it is, not
// as a regular expression. "all" matches everything. Names that are not known stay as they are.
func substitute(query string, vars map[string]string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(query); {
		switch c := query[i]; c {
		case '"', '\'', '`':
			end := closing(query, i)
			text, op, err := inString(query[i:end], operator(out.String()), vars)
			if err != nil {
				return "", err
			}
			if op != "" { // ="$host" with all hosts
				done := strings.TrimRight(out.String(), " \t\n\r")
				out.Reset()
				out.WriteString(strings.TrimSuffix(strings.TrimSuffix(done, "="), "!") + op)
			}
			out.WriteString(text)
			i = end
		case '#': // a comment
			end := len(query)
			if n := strings.IndexByte(query[i:], '\n'); n >= 0 {
				end = i + n
			}
			out.WriteString(query[i:end])
			i = end
		case '$':
			found := reVar.FindStringSubmatch(query[i:])
			if found == nil {
				out.WriteByte(c)
				i++
				continue
			}
			name := found[1] + found[2]
			value, ok := vars[name]
			switch {
			case !ok:
				value = found[0]
			case !reWord.MatchString(value):
				return "", badValue(name)
			}
			out.WriteString(value)
			i += len(found[0])
		default:
			out.WriteByte(c)
			i++
		}
	}
	return out.String(), nil
}

// closing finds the end of the string that begins at i.
func closing(query string, i int) int {
	quote := query[i]
	for k := i + 1; k < len(query); k++ {
		switch {
		case query[k] == '\\' && quote != '`':
			k++
		case query[k] == quote:
			return k + 1
		}
	}
	return len(query)
}

// operator is the operator of a matcher before a string, empty if there is none.
func operator(before string) string {
	before = strings.TrimRight(before, " \t\n\r")
	for _, op := range []string{"=~", "!~", "!=", "="} {
		if strings.HasSuffix(before, op) {
			return op
		}
	}
	return ""
}

// inString replaces variables inside a string with its quotes. newOp is not empty if the operator
// before the string has to change.
func inString(text, op string, vars map[string]string) (out, newOp string, err error) {
	quote, body := text[:1], text[1:]
	if strings.HasSuffix(body, quote) {
		body = body[:len(body)-1]
	}
	pattern := op == "=~" || op == "!~"
	if found := reVar.FindStringSubmatch(body); found != nil && found[0] == body && vars[found[1]+found[2]] == varAll && !pattern && op != "" {
		return `".*"`, map[string]string{"=": "=~", "!=": "!~"}[op], nil
	}
	var b strings.Builder
	for i := 0; i < len(body); {
		found := reVar.FindStringSubmatch(body[i:])
		if found == nil {
			b.WriteByte(body[i])
			i++
			continue
		}
		name := found[1] + found[2]
		value, ok := vars[name]
		i += len(found[0])
		switch {
		case !ok:
			b.WriteString(found[0])
			continue
		case !valid.Text(value, 0, maxValue) || quote == "`" && strings.Contains(value, "`"):
			return "", "", badValue(name)
		case pattern && value == varAll:
			b.WriteString(".*")
			continue
		case pattern:
			value = regexp.QuoteMeta(value)
		}
		if quote != "`" {
			value = strings.NewReplacer(`\`, `\\`, quote, `\`+quote).Replace(value)
		}
		b.WriteString(value)
	}
	return quote + b.String() + text[1+len(body):], "", nil
}
