package dashboards

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	maxWidgets   = 60
	maxQueries   = 10
	maxQuery     = 10_000 // bytes
	maxOptions   = 20_000 // bytes
	maxRows      = 500
	maxVariables = 8
	minSide      = 2
	maxSide      = 12
	titleMax     = 120
	textMax      = 300
)

// Kinds of data. A widget of a type shows data of one kind, except for numbers: they are ready
// metrics, queries or counts of lines.
const (
	modePreset = "preset"
	modePromQL = "promql"
	modeCount  = "count"
)

var types = map[string]string{
	"timeseries": "metrics", "stat": "metrics", "gauge": "metrics", "bargauge": "metrics", "table": "metrics", "pie": "metrics", "statusgrid": "metrics",
	"alerts": "alerts", "logs": "logs", "text": "text",
}

// Query is a PromQL query of a widget.
type Query struct {
	Expr   string `json:"expr" description:"PromQL; $name is a variable of the dashboard, $window a suitable time for rate"`
	Legend string `json:"legend" description:"Names of series, like {{host}}"`
}

// Data tells what a widget shows.
type Data struct {
	Mode    string          `json:"mode" enum:"preset,promql,count,alerts,logs,text"`
	Preset  *presets.Widget `json:"preset,omitempty"`
	Queries []Query         `json:"queries,omitempty"`
	// Count is a search in logs with steps after |. $name in a list or after a colon is a variable of
	// the dashboard, the UI puts its value there.
	Count *telemetry.LogChoice `json:"count,omitempty"`
}

// Widget is a part of a dashboard.
type Widget struct {
	ID          string         `json:"id"`
	Type        string         `json:"type" enum:"timeseries,stat,gauge,bargauge,table,pie,statusgrid,alerts,logs,text"`
	Title       string         `json:"title" maxLength:"120"`
	Description string         `json:"description" maxLength:"300"`
	W           int64          `json:"w" minimum:"2" maximum:"12" description:"Width in columns, there are 12 of them"`
	H           int64          `json:"h" minimum:"2" maximum:"12" description:"Height in rows"`
	Data        Data           `json:"data"`
	Options     map[string]any `json:"options" description:"How it looks: units, thresholds, limits; depends on the type"`
}

// Variable is a choice above a dashboard, whose value goes to the queries as $name.
type Variable struct {
	Name    string `json:"name"`
	Label   string `json:"label" maxLength:"120"`
	Source  string `json:"source" enum:"host,project,container,service" description:"Where the values come from"`
	Default string `json:"default" description:"\"all\", a value, or empty for the first one"`
}

var (
	reID      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	reVarName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,30}$`)
	sources   = []string{"host", "project", "container", "service"}
)

func (d *Data) check(kind string) bool {
	if kind != "metrics" {
		d.Preset, d.Queries, d.Count = nil, nil, nil
		return d.Mode == kind
	}
	for _, q := range d.Queries {
		if len(q.Expr) > maxQuery || !utf8.ValidString(q.Expr) || !valid.Text(q.Legend, 0, textMax) {
			return false
		}
	}
	if p := d.Preset; p != nil && (!presets.KnownWidget(p.ID) || !valid.Text(p.Project, 0, textMax) || !valid.Text(p.Host, 0, textMax) || !valid.Text(p.Legend, 0, textMax) ||
		p.By != "" && !reVarName.MatchString(p.By)) {
		return false
	}
	if d.Count != nil && !telemetry.Countable(*d.Count) {
		return false
	}
	return len(d.Queries) <= maxQueries && (d.Mode == modeCount && d.Count != nil || d.Mode == modePromQL && len(d.Queries) > 0 || d.Mode == modePreset && d.Preset != nil)
}

func checkOptions(o map[string]any) bool {
	raw, err := json.Marshal(o)
	if err != nil || len(raw) > maxOptions {
		return false
	}
	if limit, ok := o["limit"]; ok {
		n, ok := limit.(float64)
		return ok && n >= 1 && n <= maxRows
	}
	return true
}

func checkWidgets(f apperr.Fields, list []Widget) {
	if len(list) > maxWidgets {
		f.Add("widgets", "err.tooMany", "n", maxWidgets)
		return
	}
	seen := map[string]bool{}
	for i := range list {
		w := &list[i]
		at := fmt.Sprintf("widgets.%d.", i)
		kind := types[w.Type]
		if kind == "" {
			f.Add(at+"type", "err.value")
		}
		if !reID.MatchString(w.ID) || seen[w.ID] {
			f.Add(at+"id", "err.value")
		}
		seen[w.ID] = true
		if !valid.Text(w.Title, 0, titleMax) {
			f.Add(at+"title", "err.long", "n", titleMax)
		}
		if !valid.Text(w.Description, 0, textMax) {
			f.Add(at+"description", "err.long", "n", textMax)
		}
		if min(w.W, w.H) < minSide || max(w.W, w.H) > maxSide {
			f.Add(at+"w", "err.value")
		}
		if !w.Data.check(kind) {
			f.Add(at+"data", "err.value")
		}
		if w.Options == nil {
			w.Options = map[string]any{}
		}
		if !checkOptions(w.Options) {
			f.Add(at+"options", "err.value")
		}
	}
}

func checkVariables(f apperr.Fields, list []Variable) {
	if len(list) > maxVariables {
		f.Add("variables", "err.tooMany", "n", maxVariables)
	}
	seen := map[string]bool{varWindow: true}
	for _, v := range list {
		if !reVarName.MatchString(v.Name) || seen[v.Name] || !slices.Contains(sources, v.Source) || !valid.Text(v.Label, 0, titleMax) || !valid.Text(v.Default, 0, maxValue) {
			f.Add("variables", "err.dashVars")
		}
		seen[v.Name] = true
	}
}

// sameContent reports whether widgets differ only in their places and sizes.
func sameContent(a, b []Widget) bool {
	if len(a) != len(b) {
		return false
	}
	text := func(w Widget) string {
		w.W, w.H = 0, 0
		raw, _ := json.Marshal(w) // it has come from JSON
		return string(raw)
	}
	was := map[string]string{}
	for _, w := range a {
		was[w.ID] = text(w)
	}
	return !slices.ContainsFunc(b, func(w Widget) bool { return was[w.ID] != text(w) })
}
