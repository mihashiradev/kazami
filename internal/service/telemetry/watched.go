package telemetry

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/logs"
)

// CountRow is a group of a count for an alert.
type CountRow struct {
	Labels map[string]string
	Values []*float64 // over time, one if the period is not divided
}

// Counted is the answer of a count for an alert.
type Counted struct {
	Fn   string
	Unit string
	Rows []CountRow
	More bool
}

// CountStep is how a count for an alert is made.
type CountStep struct {
	Choice  LogChoice
	Project string // empty means the whole organization
	To      time.Time
	Window  time.Duration
	Windows int // one after another, the last one ends at To
	Asc     bool
	Limit   int
	// Only are the labels of the one group that is needed, nil means all.
	Only map[string]string
}

// CheckCount reports what is wrong with a count for an alert.
func CheckCount(c LogChoice) (logs.Call, error) {
	x, err := logs.Parse(c.Query)
	if err == nil {
		err = x.Stats.One()
	}
	if err != nil {
		return logs.Call{}, logError(err)
	}
	return x.Stats.Calls[0], nil
}

// Countable reports whether a choice counts lines, with any steps.
func Countable(c LogChoice) bool {
	f := apperr.Fields{}
	checkChoice(f, c)
	x, err := logs.Parse(c.Query)
	return f.Err() == nil && err == nil && x.Stats != nil && x.Stats.Check() == nil
}

// labelsOfGroups names the labels of the alerts of a count.
func labelsOfGroups(by []string) []string { return logs.LabelNames(by, "alertname", "severity") }

func (in CountStep) search() (*logSearch, error) {
	from := in.To.Add(-in.Window * time.Duration(in.Windows))
	q, err := newSearch(LogQuery{LogChoice: in.Choice, From: from, To: in.To.Add(-time.Nanosecond)})
	if err != nil {
		return nil, err
	}
	what := q.filter.Expr.Stats
	if err := what.One(); err != nil {
		return nil, logError(err)
	}
	if in.Only != nil {
		values := make([]string, len(what.By))
		for i, name := range labelsOfGroups(what.By) {
			values[i] = in.Only[name]
		}
		q.filter.Expr.Only(what.By, values)
		q.projectsOf(&q.filter.Expr)
	}
	what.Asc, what.Limit = in.Asc, in.Limit
	return q, nil
}

// WatchCount counts for a rule. Nobody asks for it, so it has the rights of the organization. It looks
// only into open stores, unless all is set: a store that nobody has written to for an hour has no lines
// for a rule, and it must not be kept in memory.
func (s *Service) WatchCount(ctx context.Context, org string, in CountStep, all bool) (Counted, error) {
	in.Windows = 1
	q, err := in.search()
	if err != nil {
		return Counted{}, err
	}
	places, err := s.placesOf(ctx, org, in.Project)
	if err != nil {
		return Counted{}, err
	}
	places = slices.DeleteFunc(places, func(p place) bool { return !q.wants(p) })
	if all {
		if err := s.openLogs(ctx, q, places); err != nil {
			return Counted{}, err
		}
	} else {
		for _, p := range places {
			if ref := s.Stores.OpenLogs(p.key); ref != nil {
				q.stores = append(q.stores, logStore{place: p, LogRef: ref})
			}
		}
	}
	defer q.release()
	if err := s.addPatterns(ctx, org, q); err != nil {
		return Counted{}, err
	}
	found, err := s.logs.Watch(ctx, q.shards(), q.filter)
	if err != nil {
		return Counted{}, logError(err)
	}
	return in.counted(q, found), nil
}

func (s *Service) placesOf(ctx context.Context, org, project string) ([]place, error) {
	stores, err := s.storesOf(ctx, org)
	var out []place
	for name, key := range stores {
		if project == "" || project == name {
			out = append(out, place{project: name, name: name, key: key})
		}
	}
	slices.SortFunc(out, func(a, b place) int { return strings.Compare(a.project, b.project) })
	return out, err
}

// CountOver counts for a page about a rule: the same as WatchCount in windows that follow each other.
// Without a person it has the rights of the organization.
func (s *Service) CountOver(ctx context.Context, m *core.Membership, org string, in CountStep) (Counted, error) {
	q, err := in.search()
	if err != nil {
		return Counted{}, err
	}
	var places []place
	if m != nil {
		places, err = s.places(ctx, m)
		places = slices.DeleteFunc(places, func(p place) bool { return in.Project != "" && p.project != in.Project })
	} else {
		places, err = s.placesOf(ctx, org, in.Project)
	}
	if err != nil {
		return Counted{}, err
	}
	if err := s.openLogs(ctx, q, slices.DeleteFunc(places, func(p place) bool { return !q.wants(p) })); err != nil {
		return Counted{}, err
	}
	defer q.release()
	if err := s.addPatterns(ctx, org, q); err != nil {
		return Counted{}, err
	}
	found, err := s.logs.Stats(ctx, q.shards(), q.filter, in.Window, q.filter.From)
	if err != nil {
		return Counted{}, logError(err)
	}
	return in.counted(q, found), nil
}

// counted gives the groups their labels. A count without groups has a zero where nothing was found.
func (in CountStep) counted(q *logSearch, found logs.StatsAnswer) Counted {
	what := q.filter.Expr.Stats
	call, unit := what.Calls[0], ""
	if len(found.Units) > 0 {
		unit = found.Units[0]
	}
	out := Counted{Fn: call.Fn, More: found.More}
	name, scale := call.Unit(unit)
	out.Unit = name
	names := labelsOfGroups(what.By)
	from, zero := q.filter.From, call.Fn == logs.Count || call.Fn == logs.Uniq
	at := map[string]int{}
	group := func(by []string) *CountRow {
		key := strings.Join(by, "\x00")
		i, ok := at[key]
		if !ok {
			i = len(out.Rows)
			at[key] = i
			row := CountRow{Labels: map[string]string{}, Values: make([]*float64, in.Windows)}
			for k, v := range by {
				if v != "" && (what.By[k] != logs.Project || v != noProject) {
					row.Labels[names[k]] = v
				}
			}
			if zero {
				for k := range row.Values {
					row.Values[k] = new(float64)
				}
			}
			out.Rows = append(out.Rows, row)
		}
		return &out.Rows[i]
	}
	if len(what.By) == 0 && zero {
		group(nil)
	}
	for _, r := range found.Rows {
		i := 0
		if !r.Time.IsZero() {
			i = int(r.Time.Sub(from) / in.Window)
		}
		if v := r.Values[0] * scale; i >= 0 && i < in.Windows && v == v { // not NaN
			group(r.By).Values[i] = &v
		}
	}
	return out
}
