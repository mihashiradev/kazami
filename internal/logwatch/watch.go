package logwatch

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/store/logs"
)

const (
	// MaxWindow is the longest time in which lines are counted.
	MaxWindow = time.Hour

	slot       = 10 * time.Second // lines are counted in slots of this length
	maxSources = 500              // of one rule
	maxText    = 1000             // characters of a line that are kept
)

// Cond says which lines of logs a rule waits for.
type Cond struct {
	Words    []string `json:"words" description:"Words and phrases, any of them is enough. * is one character, 5** is 500 and 502, a separate * is any word"`
	Without  []string `json:"without" description:"Lines with any of these are left out"`
	Level    []string `json:"level" items.enum:"error,warn,info,debug" description:"Empty means any, as in the other filters"`
	Type     []string `json:"type" items.enum:"container,system,service,file,cluster"`
	Host     []string `json:"host"`
	Name     []string `json:"name" description:"Names of containers, services and files"`
	WindowMs int64    `json:"windowMs" description:"The time in which the lines are counted"`
}

func compile(list []string) []*Pattern {
	var out []*Pattern
	for _, text := range list {
		if p := Compile(text); p != nil {
			out = append(out, p)
		}
	}
	return out
}

// Search writes the condition on the text in the language of the search in logs.
func (c Cond) Search() string {
	var out []string
	if words := compile(c.Words); len(words) > 0 {
		out = append(out, search(words))
	}
	if without := compile(c.Without); len(without) > 0 {
		out = append(out, "-"+search(without))
	}
	return strings.Join(out, " ")
}

// Rule is a condition of an organization.
type Rule struct {
	ID      string
	Project string // empty means the whole organization
	Cond    Cond
}

// Hit is a source whose lines fit a rule.
type Hit struct {
	Labels map[string]string
	Count  int
	Line   *alerting.Line // the last one
}

type source struct {
	project string
	logs.Source
	service, compose, namespace string
}

type tick struct {
	slot int64
	n    int
}

type hits struct {
	ticks []tick
	line  *alerting.Line
}

// watched is a rule at work.
type watched struct {
	Rule
	same           string // what must not change for the counts to stay
	words, without []*Pattern

	mu   sync.Mutex
	by   map[source]*hits
	full bool // there were more sources than fit
}

// Watcher compares new lines with the rules.
type Watcher struct {
	mu   sync.RWMutex
	orgs map[string][]*watched
}

// New makes a watcher without rules.
func New() *Watcher { return &Watcher{orgs: map[string][]*watched{}} }

// Set replaces the rules of an organization. The lines that were counted stay if the rule still looks
// for the same.
func (w *Watcher) Set(org string, rules []Rule) {
	w.mu.Lock()
	defer w.mu.Unlock()
	old := map[string]*watched{}
	for _, r := range w.orgs[org] {
		old[r.ID] = r
	}
	next := make([]*watched, 0, len(rules))
	for _, r := range rules {
		what := r
		what.Cond.WindowMs = 0
		raw, _ := json.Marshal(what) // texts always encode
		one := &watched{Rule: r, same: string(raw), by: map[source]*hits{}}
		if was := old[r.ID]; was != nil && was.same == one.same {
			if was.Cond.WindowMs == r.Cond.WindowMs {
				next = append(next, was)
				continue
			}
			was.mu.Lock()
			one.by, one.full = was.by, was.full
			was.by = map[source]*hits{} // a batch that is being compared now is not counted
			was.mu.Unlock()
		}
		one.words, one.without = compile(r.Cond.Words), compile(r.Cond.Without)
		next = append(next, one)
	}
	if len(next) == 0 {
		delete(w.orgs, org)
		return
	}
	w.orgs[org] = next
}

func allows(list []string, v string) bool { return len(list) == 0 || slices.Contains(list, v) }

func anyIn(list []*Pattern, low string) bool {
	return slices.ContainsFunc(list, func(p *Pattern) bool { return p.In(low) })
}

// See compares the lines of a batch that has just been written.
func (w *Watcher) See(org, project, batch string, rows []logs.Row, now time.Time) {
	w.mu.RLock()
	rules := w.orgs[org]
	w.mu.RUnlock()
	if len(rules) == 0 {
		return
	}
	for i := range rows {
		r := &rows[i]
		low := ""
		for _, x := range rules {
			c := &x.Cond
			if x.Project != "" && x.Project != project || !allows(c.Level, r.Level) || !allows(c.Type, r.Type) || !allows(c.Host, r.Host) || !allows(c.Name, r.Name) {
				continue
			}
			if low == "" {
				low = strings.ToLower(r.Message)
			}
			if anyIn(x.words, low) && !anyIn(x.without, low) {
				from := source{project: project, Source: r.Source}
				from.service, from.compose, from.namespace = r.Program()
				x.add(from, batch, r, now)
			}
		}
	}
}

func (x *watched) add(from source, batch string, r *logs.Row, now time.Time) {
	x.mu.Lock()
	defer x.mu.Unlock()
	h := x.by[from]
	if h == nil {
		if len(x.by) >= maxSources {
			x.full = true
			return
		}
		h = &hits{}
		x.by[from] = h
	}
	at := now.UnixNano() / int64(slot)
	if n := len(h.ticks); n > 0 && h.ticks[n-1].slot == at {
		h.ticks[n-1].n++
	} else {
		h.ticks = append(h.ticks, tick{at, 1})
	}
	h.line = &alerting.Line{
		ID: logs.LineID(batch, r.Number), Time: r.Time.UTC(), Level: r.Level, Type: r.Type, Host: r.Host, Name: r.Name, Project: from.project, Text: cut(r.Message, maxText),
	}
}

func cut(s string, n int) string {
	if len(s) <= n { // bytes, so it is never too long
		return s
	}
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (s source) labels() map[string]string {
	out := map[string]string{}
	for name, v := range map[string]string{alerting.LabelProject: s.project, "host": s.Host, "service": s.service, "compose": s.compose, "namespace": s.namespace} {
		if v != "" {
			out[name] = v
		}
	}
	if s.Type == logs.Container {
		out["container"] = s.Name
	}
	return out
}

// Hits counts the lines that a rule has seen in its window, by source. full means that there were
// more sources than the rule can follow.
func (w *Watcher) Hits(org, rule string, now time.Time) (list []Hit, full bool) {
	w.mu.RLock()
	i := slices.IndexFunc(w.orgs[org], func(x *watched) bool { return x.ID == rule })
	if i < 0 {
		w.mu.RUnlock()
		return nil, false
	}
	x := w.orgs[org][i]
	w.mu.RUnlock()

	x.mu.Lock()
	defer x.mu.Unlock()
	oldest := now.Add(-time.Duration(x.Cond.WindowMs)*time.Millisecond).UnixNano() / int64(slot)
	for from, h := range x.by {
		h.ticks = slices.DeleteFunc(h.ticks, func(t tick) bool { return t.slot <= oldest })
		if len(h.ticks) == 0 {
			delete(x.by, from)
			continue
		}
		n := 0
		for _, t := range h.ticks {
			n += t.n
		}
		list = append(list, Hit{from.labels(), n, h.line})
	}
	full, x.full = x.full, false
	slices.SortFunc(list, func(a, b Hit) int {
		return cmp.Or(a.Line.Time.Compare(b.Line.Time), strings.Compare(a.Line.ID, b.Line.ID))
	})
	return list, full
}
