package alerting

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// GroupInterval is how often a group may send news after its first message.
const GroupInterval = time.Minute

// GroupLabels are the labels that messages can be grouped by.
var GroupLabels = []string{LabelName, "host", "container", "service", LabelProject, LabelSeverity}

// Route decides where alerts go.
type Route struct {
	ID       string
	Matchers Matchers
	Targets  []string
	Continue bool // the routes below may take the alert too
	GroupBy  []string
	Wait     time.Duration // before the first message of a group
	Repeat   time.Duration // 0 means never
	// Personal routes take every alert that fits, whatever the other routes do.
	Personal bool
}

// Pick returns the routes that an alert takes. The last route of the list is the default one: it
// takes what nobody has stopped before it.
func Pick(routes []Route, labels map[string]string) []Route {
	var out []Route
	open := true
	for _, r := range routes {
		if !r.Personal && !open || !r.Matchers.Match(labels) {
			continue
		}
		out = append(out, r)
		if !r.Personal {
			open = r.Continue
		}
	}
	return out
}

// Alert is a firing alert as the routes see it.
type Alert struct {
	ID       string            `json:"id"`
	Rule     string            `json:"rule"`
	Name     string            `json:"name"`
	Severity string            `json:"severity"`
	Project  string            `json:"project,omitempty"`
	Labels   map[string]string `json:"labels"`
	Summary  string            `json:"summary"` // the template of the text
	Value    float64           `json:"value"`
	Unit     string            `json:"unit"`
	Series   map[string]string `json:"-"`
	FiredAt  time.Time         `json:"firedAt"`
	Acked    bool              `json:"-"`
	Line     *Line             `json:"line,omitempty"`   // only for rules on logs
	Search   *Search           `json:"search,omitempty"` // only for rules on counts of lines
	Cause    *Cause            `json:"cause,omitempty"`  // only for containers and services
}

// Target is where messages go: a channel or a person.
type Target struct {
	Off          bool
	SkipResolved bool
	// Not means that an alert must not go there at all.
	Not func(Alert) bool
	// Wait means that an alert has to wait, for example for the end of quiet hours.
	Wait func(Alert) bool
}

// Kinds of messages.
const (
	KindFired    = "fired"
	KindRepeated = "repeated"
	KindResolved = "resolved"
)

// Reasons why a message was not sent.
const (
	Silenced = "silenced"
	Skipped  = "skipped"
)

// Send is a message that is due, or the reason why there is none.
type Send struct {
	Kind   string
	Target string
	Route  string
	Reason string // empty if it has to be sent
	Alerts []Alert
}

// Group is a set of alerts that are told about together.
type Group struct {
	Created time.Time `json:"created"`
	Sent    time.Time `json:"sent"`
}

// Told is an alert that a target knows about.
type Told struct {
	Group string `json:"group"`
	Alert Alert  `json:"alert"`
}

// State remembers what has been sent. It has to be saved together with the messages.
type State struct {
	Groups map[string]*Group `json:"groups"`
	// Told is by alert and target.
	Told map[string]map[string]*Told `json:"told"`
	// Passed holds the reasons that have been written to the log already, by alert and target.
	Passed map[string]map[string]string `json:"passed"`
}

// NewState makes a state without history.
func NewState() *State {
	return &State{Groups: map[string]*Group{}, Told: map[string]map[string]*Told{}, Passed: map[string]map[string]string{}}
}

func groupID(r Route, labels map[string]string) string {
	parts := []string{r.ID}
	for _, name := range r.GroupBy {
		parts = append(parts, strconv.Quote(labels[name]))
	}
	return strings.Join(parts, "|")
}

// plan is one run of State.Plan.
type plan struct {
	*State
	now      time.Time
	routes   map[string]Route
	targets  map[string]Target
	silenced func(map[string]string) bool
	firing   map[string]Alert
	// By group and target.
	want map[string]map[string][]Alert
	gone map[string]map[string][]Alert
	out  []Send
}

func push(to map[string]map[string][]Alert, group, target string, a Alert) {
	if to[group] == nil {
		to[group] = map[string][]Alert{}
	}
	to[group][target] = append(to[group][target], a)
}

func set[V any](to map[string]map[string]V, a, b string, v V) {
	if to[a] == nil {
		to[a] = map[string]V{}
	}
	to[a][b] = v
}

func drop[V any](from map[string]map[string]V, a, b string) {
	delete(from[a], b)
	if len(from[a]) == 0 {
		delete(from, a)
	}
}

// Plan compares firing alerts with what has been told and returns the messages that are due.
func (s *State) Plan(now time.Time, alerts []Alert, routes []Route, targets map[string]Target, silenced func(map[string]string) bool) []Send {
	p := &plan{
		State: s, now: now, targets: targets, silenced: silenced, routes: map[string]Route{}, firing: map[string]Alert{},
		want: map[string]map[string][]Alert{}, gone: map[string]map[string][]Alert{},
	}
	for _, r := range routes {
		p.routes[r.ID] = r
	}
	alerts = slices.Clone(alerts)
	slices.SortFunc(alerts, func(a, b Alert) int { return strings.Compare(a.ID, b.ID) })
	for _, a := range alerts {
		p.firing[a.ID] = a
		seen := map[string]bool{}
		for _, r := range Pick(routes, a.Labels) {
			g := groupID(r, a.Labels)
			for _, t := range r.Targets {
				// Two routes may lead to one channel, one message is enough.
				if to, ok := targets[t]; !ok || seen[t] || to.Not != nil && to.Not(a) {
					continue
				}
				seen[t] = true
				push(p.want, g, t, a)
				if s.Groups[g] == nil {
					s.Groups[g] = &Group{Created: now}
				}
			}
		}
	}
	for _, id := range sorted(s.Told) {
		if _, ok := p.firing[id]; ok {
			continue
		}
		for t, told := range s.Told[id] {
			if _, ok := targets[t]; !ok {
				drop(s.Told, id, t)
				continue
			}
			push(p.gone, told.Group, t, told.Alert)
			if s.Groups[told.Group] == nil {
				s.Groups[told.Group] = &Group{Created: now}
			}
		}
	}
	for id := range s.Passed {
		if _, ok := p.firing[id]; !ok {
			delete(s.Passed, id)
		}
	}
	for _, g := range sorted(s.Groups) {
		p.group(g)
	}
	return p.out
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (p *plan) group(id string) {
	g := p.Groups[id]
	routeID, _, _ := strings.Cut(id, "|")
	r := p.routes[routeID]
	due := g.Created.Add(r.Wait)
	if !g.Sent.IsZero() {
		due = g.Sent.Add(GroupInterval)
	}
	ready := !p.now.Before(due)
	sent := false
	for _, t := range sorted(p.want[id]) {
		if news := p.news(t, routeID, p.want[id][t]); ready && len(news) > 0 {
			for _, a := range news {
				set(p.Told, a.ID, t, &Told{Group: id, Alert: a})
			}
			p.out = append(p.out, Send{Kind: KindFired, Target: t, Route: routeID, Alerts: news})
			sent = true
		}
	}
	for _, t := range sorted(p.gone[id]) {
		if ready && p.resolve(t, routeID, p.gone[id][t]) {
			sent = true
		}
	}
	if !sent && r.Repeat > 0 && !g.Sent.IsZero() && !p.now.Before(g.Sent.Add(r.Repeat)) {
		sent = p.repeat(id, routeID)
	}
	if sent {
		g.Sent = p.now
	}
	if len(p.want[id]) == 0 && !p.known(id) {
		delete(p.Groups, id)
	}
}

func (p *plan) known(group string) bool {
	for _, by := range p.Told {
		for _, told := range by {
			if told.Group == group {
				return true
			}
		}
	}
	return false
}

// news picks the alerts that a target has to learn about.
func (p *plan) news(target, route string, list []Alert) (out []Alert) {
	to := p.targets[target]
	for _, a := range list {
		if p.Told[a.ID][target] != nil {
			continue
		}
		reason := ""
		switch {
		case p.silenced(a.Labels):
			reason = Silenced
		case to.Off:
			reason = Skipped
		}
		if reason != "" {
			if p.Passed[a.ID][target] != reason {
				set(p.Passed, a.ID, target, reason)
				p.out = append(p.out, Send{Kind: KindFired, Target: target, Route: route, Reason: reason, Alerts: []Alert{a}})
			}
			continue
		}
		if to.Wait != nil && to.Wait(a) {
			continue
		}
		out = append(out, a)
	}
	return out
}

// resolve tells a target that alerts are over.
func (p *plan) resolve(target, route string, list []Alert) (sent bool) {
	to := p.targets[target]
	tell := map[string][]Alert{}
	for _, a := range list {
		reason := ""
		switch {
		case to.Wait != nil && to.Wait(a):
			continue
		case p.silenced(a.Labels):
			reason = Silenced
		case to.Off, to.SkipResolved:
			reason = Skipped
		}
		drop(p.Told, a.ID, target)
		tell[reason] = append(tell[reason], a)
	}
	for _, reason := range sorted(tell) {
		p.out = append(p.out, Send{Kind: KindResolved, Target: target, Route: route, Reason: reason, Alerts: tell[reason]})
		sent = sent || reason == ""
	}
	return sent
}

// repeat reminds about alerts that nobody works on.
func (p *plan) repeat(group, route string) (sent bool) {
	for _, t := range sorted(p.want[group]) {
		to := p.targets[t]
		var list []Alert
		for _, a := range p.want[group][t] {
			if told := p.Told[a.ID][t]; told == nil || a.Acked || to.Off || p.silenced(a.Labels) || to.Wait != nil && to.Wait(a) {
				continue
			}
			p.Told[a.ID][t].Alert = a
			list = append(list, a)
		}
		if len(list) > 0 {
			p.out = append(p.out, Send{Kind: KindRepeated, Target: t, Route: route, Alerts: list})
			sent = true
		}
	}
	return sent
}

// Forget drops alerts without telling anybody: nobody looks after them any more.
func (s *State) Forget(gone func(Alert) bool) {
	for id, by := range s.Told {
		for t, told := range by {
			if gone(told.Alert) {
				drop(s.Told, id, t)
			}
		}
	}
}
