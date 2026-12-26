package dashboards

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

// Kinds of names that a dashboard takes from its organization.
const (
	kindProject   = "project"
	kindHost      = "host"
	kindContainer = "container"
	kindService   = "service"
	kindSource    = "source" // what writes a log: a container, a service or a file
	kindMetric    = "metric"
)

var kinds = []string{kindProject, kindHost, kindContainer, kindService, kindSource, kindMetric}

var (
	labelKinds = map[string]string{
		metrics.ProjectLabel: kindProject, metrics.HostLabel: kindHost, "container": kindContainer,
		"job": kindService, metrics.ServiceLabel: kindService, "source": kindSource,
	}
	logKinds = map[string]string{logs.Project: kindProject, logs.Host: kindHost, logs.Name: kindSource}

	reMatcher = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)\s*(=~|=)\s*$`)
	reEscaped = regexp.MustCompile(`\\(.)`)
)

// rename changes a name in a dashboard: it returns another one, "all", or the same one. at is the
// number of the widget, -1 outside of widgets. A name from a regular expression comes with its pattern.
type rename func(at int, kind, name, pattern string) string

// anything reports whether a value is not a name: it means everything or is a variable.
func anything(value string) bool {
	return value == "" || value == varAll || value == ".*" || value == ".+" || strings.Contains(value, "$")
}

func (fn rename) one(at int, kind string, value *string) {
	if !anything(*value) {
		*value = fn(at, kind, *value, "")
	}
}

func (fn rename) list(at int, kind string, values []string) []string {
	for i := range values {
		fn.one(at, kind, &values[i])
	}
	if slices.Contains(values, varAll) {
		return nil
	}
	return values
}

func (fn rename) option(at int, kind string, options map[string]any, all string) {
	value, ok := options[kind].(string)
	if !ok {
		return
	}
	if fn.one(at, kind, &value); value == varAll {
		value = all
	}
	options[kind] = value
}

// dashboard changes the names in a dashboard, except for its own project.
func (fn rename) dashboard(in *DashboardInput) {
	for i := range in.Variables {
		v := &in.Variables[i]
		if v.Source == sourceLabel {
			v.Match = fn.query(-1, v.Match)
			continue
		}
		fn.one(-1, v.Source, &v.Default)
	}
	for at := range in.Widgets {
		w := &in.Widgets[at]
		switch w.Data.Mode {
		case modePreset:
			fn.one(at, kindProject, &w.Data.Preset.Project)
			fn.one(at, kindHost, &w.Data.Preset.Host)
		case modePromQL:
			for i := range w.Data.Queries {
				q := &w.Data.Queries[i]
				q.Expr = fn.query(at, q.Expr)
			}
		case modeCount:
			c := w.Data.Count
			c.Project, c.Host, c.Name = fn.list(at, kindProject, c.Project), fn.list(at, kindHost, c.Host), fn.list(at, kindSource, c.Name)
			c.Query = logs.Rename(c.Query, func(field, value string) string {
				if fn.one(at, logKinds[field], &value); value == varAll {
					return ""
				}
				return value
			})
		case "alerts":
			fn.option(at, kindProject, w.Options, varAll)
		case "logs":
			fn.option(at, kindHost, w.Options, "")
		}
	}
}

// query changes the names in the matchers of a PromQL query. The rest of its text stays as it was
// written. Matchers with != and !~ do not need the name to exist, so they stay too.
func (fn rename) query(at int, text string) string {
	var out strings.Builder
	from := 0 // what is not in out yet
	for i := 0; i < len(text); {
		switch text[i] {
		case '#':
			if n := strings.IndexByte(text[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(text)
			}
		case '"', '\'', '`':
			end := closing(text, i)
			if m := reMatcher.FindStringSubmatchIndex(text[:i]); m != nil {
				value, ok := unquote(text[i:end])
				kind, op := labelKinds[text[m[2]:m[3]]], text[m[4]:m[5]]
				if ok && kind != "" && !anything(value) {
					if now := fn.matcher(at, kind, value, op == "=~"); now != value {
						if now == ".*" {
							op = "=~"
						}
						out.WriteString(text[from:m[4]] + op + text[m[5]:i] + quoted(now))
						from = end
					}
				}
			}
			i = end
		default:
			i++
		}
	}
	return out.String() + text[from:]
}

func (fn rename) matcher(at int, kind, value string, pattern bool) string {
	if !pattern {
		if fn.one(at, kind, &value); value == varAll {
			return ".*"
		}
		return value
	}
	parts := []string{value}
	if !strings.ContainsAny(value, "([") {
		parts = strings.Split(value, "|")
	}
	all := false // the other names of the list are gone too, so all of them are told
	for i, part := range parts {
		name := reEscaped.ReplaceAllString(part, "$1")
		if anything(name) {
			continue
		}
		switch now := fn(at, kind, name, part); now {
		case name:
		case varAll:
			all = true
		default:
			parts[i] = regexp.QuoteMeta(now)
		}
	}
	if all {
		return ".*"
	}
	return strings.Join(parts, "|")
}

func unquote(text string) (string, bool) {
	if text[0] == '\'' && len(text) > 1 { // Go has only single characters in such quotes
		text = `"` + strings.ReplaceAll(strings.ReplaceAll(text[1:len(text)-1], `\'`, `'`), `"`, `\"`) + `"`
	}
	value, err := strconv.Unquote(text)
	return value, err == nil
}

func quoted(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(value) + `"`
}

// known reports whether a name is in a list; a pattern is enough to fit one of them.
func known(list []string, name, pattern string) bool {
	if slices.Contains(list, name) {
		return true
	}
	if pattern == "" || pattern == name && regexp.QuoteMeta(name) == name {
		return false
	}
	re, err := regexp.Compile("^(?:" + pattern + ")$")
	return err != nil || slices.ContainsFunc(list, re.MatchString)
}
