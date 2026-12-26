// Package notify sends messages about alerts: to chats, phones, mail, webhooks and services that keep
// incidents.
package notify

import (
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// KindTest is a message that checks a channel.
const KindTest = "test"

const (
	maxItems  = 10  // alerts in one message, the rest is a number
	maxText   = 400 // characters of one text
	maxLine   = 600 // characters of a line of a log
	maxLabels = 8
)

// Message is news about alerts.
type Message struct {
	Kind   string // fired, repeated, resolved or test
	Org    string // short name
	Alerts []alerting.Alert
	At     time.Time
	Hub    string // public address of the hub
}

// BuiltIn is the prefix of the rules of the hub itself: their texts are translated.
const BuiltIn = "hub-"

// item is one alert in the form for people.
type item struct {
	Title, Text, Labels string
	Line                string // of a log
	URL                 string // of its own, only if there are more alerts in the message
}

// card is a message in the form for people.
type card struct {
	Title    string
	Items    []item
	More     string // "and 5 more"
	OpenText string
	URL      string
	Color    int
	Resolved bool
}

var colors = map[string]int{alerting.Critical: 0xC94A3A, alerting.Warning: 0xD4892A, alerting.Info: 0x6B7280}

const green = 0x3F9A62

func builtIn(a alerting.Alert, lang i18n.Lang, what string) (string, bool) {
	id, ok := strings.CutPrefix(a.Rule, BuiltIn)
	if !ok {
		return "", false
	}
	return i18n.T(lang, apperr.M("alerts.builtin."+id+"."+what)), true
}

// Name returns the name of an alert in a language.
func Name(a alerting.Alert, lang i18n.Lang) string {
	if text, ok := builtIn(a, lang, "name"); ok {
		return text
	}
	return a.Name
}

// Summary returns the text of an alert in a language.
func Summary(a alerting.Alert, lang i18n.Lang) string {
	text, ok := builtIn(a, lang, "summary")
	if !ok {
		text = a.Summary
	}
	return alerting.Render(text, a.Labels, alerting.FormatValue(a.Value, a.Unit, string(lang)))
}

// Cause says why something has failed, empty if nobody knows.
func Cause(a alerting.Alert, lang i18n.Lang) string {
	c := a.Cause
	if c == nil || c.Reason == agentproto.TroubleOther && c.Detail == "" {
		return ""
	}
	text := i18n.T(lang, apperr.M("alerts.cause."+c.Reason))
	if c.Code != 0 {
		text += i18n.T(lang, apperr.M("alerts.cause.code", "n", c.Code))
	}
	if c.Detail != "" {
		text += ": " + c.Detail
	}
	return text
}

func short(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

func labelsText(labels map[string]string) string {
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(labels)) {
		// Ids of channels and rules in the alerts of the hub are for programs.
		if name != alerting.LabelName && !strings.HasSuffix(name, "_id") && len(parts) < maxLabels {
			parts = append(parts, name+"="+short(labels[name], 60))
		}
	}
	return strings.Join(parts, " · ")
}

func lasted(d time.Duration, lang i18n.Lang) string {
	minutes := max(1, int(d.Round(time.Minute)/time.Minute))
	switch {
	case minutes < 60:
		return i18n.T(lang, apperr.M("notify.min", "n", minutes))
	case minutes < 48*60:
		return i18n.T(lang, apperr.M("notify.hour", "n", minutes/60, "m", minutes%60))
	}
	return i18n.T(lang, apperr.M("notify.day", "n", minutes/60/24))
}

func (m Message) link(a *alerting.Alert) string {
	q := url.Values{"org": {m.Org}}
	if a != nil && a.Line != nil && m.Kind != KindTest {
		return m.Hub + "/logs?" + situation(q, a.Line).Encode()
	}
	if a != nil && a.Search != nil && m.Kind != KindTest {
		return m.Hub + "/logs?" + counted(q, a).Encode()
	}
	if a != nil && m.Kind != KindTest {
		q.Set("alert", a.ID)
	}
	return m.Hub + "/alerts?" + q.Encode()
}

// How much of a log is shown around the line that has raised an alert.
const (
	before = 10 * time.Minute
	after  = 5 * time.Minute
)

// situation opens the log around a line with the line chosen. The UI makes the same links, see
// src/lib/alerting.js.
func situation(q url.Values, l *alerting.Line) url.Values {
	for name, v := range map[string]string{
		"type": l.Type, "host": l.Host, "name": l.Name, "project": l.Project, "line": l.ID, "at": l.Time.UTC().Format(time.RFC3339Nano),
		"from": ms(l.Time.Add(-before)), "to": ms(l.Time.Add(after)),
	} {
		if v != "" {
			q.Set(name, v)
		}
	}
	return q
}

func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// counted opens the count that has raised an alert, from the lines that it had counted. The UI makes
// the same links, see src/lib/alerting.js.
func counted(q url.Values, a *alerting.Alert) url.Values {
	c := a.Search
	q.Set("q", c.Query)
	for name, list := range map[string][]string{"level": c.Level, "type": c.Type, "host": c.Host, "name": c.Name, "project": {c.Project}} {
		if text := strings.Join(list, ","); text != "" {
			q.Set(name, text)
		}
	}
	q.Set("from", ms(a.FiredAt.Add(-time.Duration(c.WindowMs)*time.Millisecond)))
	q.Set("to", ms(a.FiredAt.Add(after)))
	return q
}

// card makes the texts of a message.
func (m Message) card(lang i18n.Lang) card {
	t := func(key string, kv ...any) string { return i18n.T(lang, apperr.M("notify."+key, kv...)) }
	c := card{OpenText: t("open"), URL: m.link(nil), Color: green, Resolved: m.Kind == alerting.KindResolved}
	if !c.Resolved {
		c.Color = colors[alerting.Info]
		for _, s := range alerting.Severities {
			if slices.ContainsFunc(m.Alerts, func(a alerting.Alert) bool { return a.Severity == s }) {
				c.Color = colors[s]
				break
			}
		}
	}
	if len(m.Alerts) == 1 {
		c.Title, c.URL = t(m.Kind+".one", "name", short(Name(m.Alerts[0], lang), 150)), m.link(&m.Alerts[0])
	} else {
		c.Title = t(m.Kind+".many", "n", len(m.Alerts))
	}
	for _, a := range m.Alerts[:min(len(m.Alerts), maxItems)] {
		i := item{Labels: labelsText(a.Labels)}
		if len(m.Alerts) > 1 {
			i.Title = short(Name(a, lang), 150)
		}
		if c.Resolved {
			i.Text = t("lasted", "time", lasted(m.At.Sub(a.FiredAt), lang))
		} else {
			i.Text = short(Summary(a, lang), maxText)
			if a.Line != nil {
				if a.Summary == a.Name { // the rule has no text of its own
					i.Text = t("lines", "n", alerting.FormatValue(a.Value, a.Unit, string(lang)))
				}
				i.Line = short(a.Line.Text, maxLine/min(len(m.Alerts), 3))
			} else if a.Cause != nil {
				if why := Cause(a, lang); why != "" {
					i.Text += "\n" + short(why, maxText)
				}
				i.Line = short(a.Cause.Line, maxLine/min(len(m.Alerts), 3))
			}
		}
		if (a.Line != nil || a.Search != nil) && len(m.Alerts) > 1 {
			i.URL = m.link(&a)
		}
		c.Items = append(c.Items, i)
	}
	if n := len(m.Alerts) - maxItems; n > 0 {
		c.More = t("more", "n", n)
	}
	return c
}

// Sample is the alert of a test message.
func Sample(lang i18n.Lang, at time.Time) alerting.Alert {
	t := func(key string) string { return i18n.T(lang, apperr.M("notify.sample."+key)) }
	return alerting.Alert{
		ID: "test", Rule: "test", Name: t("name"), Severity: alerting.Info, Summary: t("summary"), FiredAt: at,
		Labels: map[string]string{alerting.LabelName: t("name"), alerting.LabelSeverity: alerting.Info},
	}
}
