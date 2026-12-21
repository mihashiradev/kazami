// Package notify sends messages about alerts: Telegram, Slack, Discord, mail, webhooks, PagerDuty
// and incident.io.
package notify

import (
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
)

// KindTest is a message that checks a channel.
const KindTest = "test"

const (
	maxItems  = 10  // alerts in one message, the rest is a number
	maxText   = 400 // characters of one text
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
type item struct{ Title, Text, Labels string }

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
	if a != nil && m.Kind != KindTest {
		q.Set("alert", a.ID)
	}
	return m.Hub + "/alerts?" + q.Encode()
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
