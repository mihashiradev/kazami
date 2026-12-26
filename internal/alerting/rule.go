package alerting

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// States of an alert.
const (
	Pending = "pending"
	Firing  = "firing"
)

// Patience is how many evaluations a firing alert outlives its data: a host that has gone silent
// has not become healthy.
const Patience = 2

// Ops are the comparisons of a rule. An empty one means "there is data".
var Ops = []string{"", ">", ">=", "<", "<=", "==", "!="}

// Condition returns the PromQL of a rule. It gives the series for which the alert is on.
func Condition(query, op string, threshold float64) string {
	if op == "" {
		return query
	}
	return fmt.Sprintf("(%s) %s %s", query, op, strconv.FormatFloat(threshold, 'g', -1, 64))
}

// Sample is a series for which the condition of a rule is true.
type Sample struct {
	Labels map[string]string
	Value  float64
	Line   *Line // only for rules on logs
}

// Instance is an alert of one series.
type Instance struct {
	ID      string
	Series  map[string]string // labels of the series, without those of the rule
	State   string
	Since   time.Time // when the condition became true
	FiredAt time.Time // zero while it is pending
	Value   float64
	Missing int    // evaluations without data in a row
	Line    *Line  // the line that has raised it, only for rules on logs
	Cause   *Cause // why, nil if nobody knows
}

// InstanceID names the alert of a series. It does not change while the rule and the labels stay
// the same.
func InstanceID(rule string, series map[string]string) string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(series)) {
		_, _ = fmt.Fprintf(h, "%q=%q,", name, series[name])
	}
	return rule + "-" + hex.EncodeToString(h.Sum(nil))[:16]
}

// Step is the result of an evaluation.
type Step struct {
	Now             map[string]*Instance
	Fired, Resolved []*Instance
}

// Lost lists firing alerts whose series are not among the samples: the caller has to find out
// whether they still have data.
func Lost(rule string, old map[string]*Instance, samples []Sample) (ids []string) {
	have := map[string]bool{}
	for _, s := range samples {
		have[InstanceID(rule, s.Labels)] = true
	}
	for id, i := range old {
		if i.State == Firing && !have[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// Advance moves alerts to the next moment. noData names the lost alerts that have no data at all.
func Advance(rule string, old map[string]*Instance, samples []Sample, noData map[string]bool, hold time.Duration, now time.Time) Step {
	out := Step{Now: make(map[string]*Instance, len(samples))}
	for _, s := range samples {
		id := InstanceID(rule, s.Labels)
		if out.Now[id] != nil {
			continue
		}
		i := &Instance{ID: id, Series: s.Labels, State: Pending, Since: now, Line: s.Line}
		if was := old[id]; was != nil {
			copied := *was
			i = &copied
		}
		i.Value, i.Missing = s.Value, 0
		if i.State == Pending && now.Sub(i.Since) >= hold {
			i.State, i.FiredAt = Firing, now
			out.Fired = append(out.Fired, i)
		}
		out.Now[id] = i
	}
	for id, was := range old {
		if out.Now[id] != nil || was.State != Firing {
			continue
		}
		if noData[id] && was.Missing < Patience {
			copied := *was
			copied.Missing++
			out.Now[id] = &copied
			continue
		}
		out.Resolved = append(out.Resolved, was)
	}
	order := func(a, b *Instance) int { return strings.Compare(a.ID, b.ID) }
	slices.SortFunc(out.Fired, order)
	slices.SortFunc(out.Resolved, order)
	return out
}
