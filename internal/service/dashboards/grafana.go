package dashboards

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Dashboards of Grafana become dashboards of Kazami here. The demo does the same in
// src/lib/dashboards/grafana.js, and testdata/grafana holds both to the same answers:
// node tools/grafana-check.mjs.

// GrafanaReport tells what has become of a dashboard of Grafana.
type GrafanaReport struct {
	Panels []GrafanaPanel `json:"panels" description:"In the order of the dashboard"`
	Notes  []GrafanaNote  `json:"notes" description:"What is about the whole dashboard"`
}

// GrafanaPanel tells what has become of a panel.
type GrafanaPanel struct {
	Title  string        `json:"title"`
	Type   string        `json:"type" description:"The type of the panel in Grafana"`
	Widget string        `json:"widget" description:"Id of the widget, empty if there is none"`
	Result string        `json:"result" enum:"full,partial,none"`
	Notes  []GrafanaNote `json:"notes" description:"Why it is not full"`
}

// GrafanaNote is a difference from what was in Grafana.
type GrafanaNote struct {
	Code string `json:"code" enum:"type,source,empty,library,html,transform,repeat,unit,bits,overrides,mapping,thresholds,queries,query,math,reducer,period,alert,fixed,interval,dropped,filter,multi,annotations,links,parts" description:"type: there is no such widget; source: other data than metrics of Prometheus; empty: no queries; library: the panel itself is not in the file; html: only the text is left; transform: the data is shown as it is, without transformations; repeat: one widget instead of one for every value; unit: a number without a unit; bits: bytes instead; overrides: some series looked different; mapping: numbers instead of words; thresholds: too many colors; queries: only the first ones are left; query: it is not PromQL; math: no expressions of Grafana; reducer: the last value instead; period: the panel had its own time; alert: no alert; fixed: the variable has become its value; interval: Kazami chooses it; dropped: the variable shows everything; filter: all values are offered; multi: one value or all; annotations, links: none; parts: the dashboard is divided"`
	Name string `json:"name" description:"What it is about: a type, a variable, a unit"`
	Text string `json:"text" description:"The value of a variable, a number"`
}

// node is a part of a file whose types nobody promises.
type node struct{ v any }

func (n node) at(path ...string) node {
	for _, key := range path {
		m, _ := n.v.(map[string]any)
		n = node{m[key]}
	}
	return n
}

func (n node) str() string {
	switch v := n.v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func (n node) num() (float64, bool) {
	switch v := n.v.(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

func (n node) or(other float64) float64 {
	if f, ok := n.num(); ok {
		return f
	}
	return other
}

func (n node) yes() bool { return n.v == true }

func (n node) object() bool { _, ok := n.v.(map[string]any); return ok }

func (n node) list() (out []node) {
	list, _ := n.v.([]any)
	for _, v := range list {
		out = append(out, node{v})
	}
	return out
}

// grafanaOf finds a dashboard of Grafana in a file: as it is, in the answer of its API, or as a resource.
func grafanaOf(raw []byte) (node, bool) {
	var root node
	if json.Unmarshal(raw, &root.v) != nil || root.at("kazami").v != nil {
		return root, false
	}
	for _, d := range []node{root, root.at("spec"), root.at("dashboard"), root.at("dashboard", "spec")} {
		if d.at("elements").object() && d.at("layout").object() {
			return classic(d), true
		}
		if len(d.at("panels").list())+len(d.at("rows").list()) > 0 {
			return d, true
		}
	}
	return root, false
}

type grafana struct {
	inputs  map[string]node   // what the file asks for: data sources and constants
	library node              // panels that are kept apart
	names   map[string]string // variables that stay, by their old names
	values  map[string]string // variables that become their values, "all" for everything
	sources map[string]string // variables that choose a data source
	used    map[string]bool
	hidden  map[string]bool // constants: nobody has chosen them
	notes   []GrafanaNote
}

// part is a widget with its place in Grafana, or a panel that has none.
type part struct {
	widget     *Widget
	panel      *GrafanaPanel // nil for the title of a section
	x, y, w, h float64
}

// fromGrafana makes dashboards of one of Grafana: several if there are too many panels for one.
func fromGrafana(d node) ([]DashboardInput, []*GrafanaReport) {
	g := &grafana{inputs: map[string]node{}, library: d.at("__elements"), names: map[string]string{}, values: map[string]string{}, sources: map[string]string{}, used: map[string]bool{}, hidden: map[string]bool{}}
	for _, in := range d.at("__inputs").list() {
		g.inputs[in.at("name").str()] = in
	}
	variables := g.variables(d.at("templating", "list").list())
	sections := g.sections(d)
	// A constant is often only the name of the data source
	g.notes = slices.DeleteFunc(g.notes, func(n GrafanaNote) bool { return n.Code == "fixed" && g.hidden[n.Name] && !g.used[n.Name] })
	annotations, links := 0, len(d.at("links").list())
	for _, a := range d.at("annotations", "list").list() {
		if a.at("builtIn").v == nil || a.at("builtIn").v == 0.0 || a.at("builtIn").v == false {
			annotations++
		}
	}
	if annotations > 0 {
		g.note("annotations", "", strconv.Itoa(annotations))
	}
	if links > 0 {
		g.note("links", "", strconv.Itoa(links))
	}

	tags := []string{}
	for _, tag := range d.at("tags").list() {
		if text := cut(strings.ToLower(clean(tag.str())), tagMax); text != "" && len(tags) < maxTags && !slices.Contains(tags, text) {
			tags = append(tags, text)
		}
	}
	title := cmp.Or(clean(d.at("title").str()), "Grafana")
	pages := divide(sections)
	var out []DashboardInput
	var reports []*GrafanaReport
	for i, page := range pages {
		in := DashboardInput{Title: cut(title, titleMax), Description: cut(clean(d.at("description").str()), textMax), Tags: tags, Variables: slices.Clone(variables), Widgets: []Widget{}}
		report := &GrafanaReport{Panels: []GrafanaPanel{}, Notes: append([]GrafanaNote{}, g.notes...)}
		if len(pages) > 1 {
			end := fmt.Sprintf(" (%d/%d)", i+1, len(pages))
			in.Title = cut(title, titleMax-len(end)) + end
			report.Notes = append([]GrafanaNote{{Code: "parts", Text: strconv.Itoa(len(pages))}}, report.Notes...)
		}
		for _, p := range page {
			if p.widget != nil {
				p.widget.ID = fmt.Sprintf("w%d", len(in.Widgets)+1)
				in.Widgets = append(in.Widgets, *p.widget)
			}
			if p.panel != nil {
				if p.widget != nil {
					p.panel.Widget = p.widget.ID
				}
				report.Panels = append(report.Panels, *p.panel)
			}
		}
		out, reports = append(out, in), append(reports, report)
	}
	return out, reports
}

func (g *grafana) note(code, name, text string) {
	g.notes = append(g.notes, GrafanaNote{code, name, text})
}

// clean leaves what may be in a title: one line without characters that cannot be seen.
func clean(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

func cut(text string, most int) string {
	if r := []rune(text); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return text
}

// divide puts the sections on pages that are not too long. A section is broken only if it is too long itself.
func divide(sections [][]part) [][]part {
	count := func(list []part) (n int) {
		for _, p := range list {
			if p.widget != nil {
				n++
			}
		}
		return n
	}
	pages, have := [][]part{{}}, 0
	add := func(list []part, n int) {
		if have > 0 && have+n > maxWidgets {
			pages, have = append(pages, []part{}), 0
		}
		pages[len(pages)-1] = append(pages[len(pages)-1], list...)
		have += n
	}
	for _, s := range sections {
		if n := count(s); n <= maxWidgets {
			add(s, n)
			continue
		}
		for i := range s {
			add(s[i:i+1], count(s[i:i+1]))
		}
	}
	return pages
}

// ——— Variables ———

var (
	reLabelValues = regexp.MustCompile(`(?s)^\s*label_values\(\s*(?:(.+),)?\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\)\s*$`)
	reQueryResult = regexp.MustCompile(`(?s)^\s*query_result\(\s*(.+?)\s*\)\s*$`)
	reCaptured    = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)=\\?"\(`)
	reSelector    = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*\s*(\{[^{}]*\})?$|^\{[^{}]+\}$`)
	reUse         = regexp.MustCompile(`\$\{(\w+)(?:\.[^:}]+)?(?::[^}]*)?\}|\[\[(\w+)(?::\w+)?\]\]|\$(\w+)`)
	reNotName     = regexp.MustCompile(`[^a-zA-Z0-9_]`)
)

// variables decides about every variable of a dashboard: it stays, or becomes its value everywhere.
func (g *grafana) variables(list []node) []Variable {
	out := []Variable{}
	for _, v := range list {
		name, kind := v.at("name").str(), v.at("type").str()
		current := g.constant(v.at("current", "value"))
		if name == "" {
			continue
		}
		switch kind {
		case "datasource":
			g.sources[name] = v.at("query").str()
		case "interval":
			g.names[name] = varWindow
			g.note("interval", name, "")
		case "constant", "textbox", "custom":
			value := cmp.Or(current, g.constant(v.at("query")))
			if kind == "custom" && current == "" {
				first, _, _ := strings.Cut(v.at("query").str(), ",")
				if _, after, ok := strings.Cut(first, " : "); ok {
					first = after
				}
				value = strings.TrimSpace(first)
				if v.at("includeAll").yes() {
					value = varAll
				}
			}
			g.values[name], g.hidden[name] = value, kind == "constant"
			g.note("fixed", name, value)
		case "query":
			one, ok := g.labelValues(v)
			if ok && len(out) < maxVariables {
				out = append(out, one)
				g.names[name] = one.Name
				if re := strings.Trim(v.at("regex").str(), "/"); re != "" && re != ".*" && !reQueryResult.MatchString(queryOf(v)) {
					g.note("filter", name, "")
				}
				if v.at("multi").yes() {
					g.note("multi", name, "")
				}
				continue
			}
			fallthrough
		default:
			g.values[name] = varAll
			g.note("dropped", name, "")
		}
	}
	return out
}

// constant is the value of a variable; a file for other people has the name of an input there.
func (g *grafana) constant(v node) string {
	if list := v.list(); len(list) == 1 {
		v = list[0]
	} else if len(list) > 1 {
		return varAll
	}
	text := v.str()
	if text == "$__all" {
		return varAll
	}
	if m := reUse.FindStringSubmatch(text); m != nil && m[0] == text {
		if in, ok := g.inputs[m[1]+m[2]+m[3]]; ok {
			return in.at("value").str()
		}
	}
	return text
}

func queryOf(v node) string {
	if q := v.at("query"); q.object() {
		return q.at("query").str()
	}
	return cmp.Or(v.at("query").str(), v.at("definition").str())
}

func (g *grafana) labelValues(v node) (Variable, bool) {
	var match, label string
	if m := reLabelValues.FindStringSubmatch(queryOf(v)); m != nil {
		match, label = strings.TrimSpace(m[1]), m[2]
	} else if m := reQueryResult.FindStringSubmatch(queryOf(v)); m != nil {
		if found := reCaptured.FindStringSubmatch(v.at("regex").str()); found != nil {
			match, label = m[1], found[1]
		}
	}
	match, _ = g.query(match)
	if label == "" || match != "" && !reSelector.MatchString(match) || len(match) > maxQuery {
		return Variable{}, false
	}
	name := reNotName.ReplaceAllString(v.at("name").str(), "_")
	if name = name[:min(len(name), 28)]; name == varWindow || name == varRange || name[0] >= '0' && name[0] <= '9' {
		name = "v_" + name
	}
	out := Variable{Name: name, Label: cut(clean(v.at("label").str()), titleMax), Source: sourceLabel, Match: match, LabelName: label}
	if current := v.at("current", "value"); v.at("includeAll").yes() && (g.constant(current) == "" || g.constant(current) == varAll) {
		out.Default = varAll
	}
	return out, true
}

// uses puts something instead of every use of a variable.
func uses(text string, fn func(name string, glued bool) (string, bool)) string {
	var out strings.Builder
	from := 0
	for _, m := range reUse.FindAllStringSubmatchIndex(text, -1) {
		var name string
		for i := 2; i < 8; i += 2 {
			if m[i] >= 0 {
				name = text[m[i]:m[i+1]]
			}
		}
		glued := m[1] < len(text) && (text[m[1]] == '_' || text[m[1]] >= '0' && text[m[1]] <= '9' || text[m[1]]|0x20 >= 'a' && text[m[1]]|0x20 <= 'z')
		if now, ok := fn(name, glued); ok {
			out.WriteString(text[from:m[0]] + now)
			from = m[1]
		}
	}
	return out.String() + text[from:]
}

func use(name string, glued bool) string {
	if glued {
		return "${" + name + "}"
	}
	return "$" + name
}

// query writes a query with the variables of Kazami.
func (g *grafana) query(text string) (string, error) {
	text = uses(text, func(name string, glued bool) (string, bool) {
		switch now, ok := g.names[name]; {
		case ok:
			return use(now, glued), true
		case name == "__interval" || name == "__rate_interval" || strings.HasPrefix(name, "__auto_interval"):
			return use(varWindow, glued), true
		case name == "__interval_ms" || name == "__rate_interval_ms":
			return "($" + varWindow + " * 1000)", true
		case name == "__range" || name == "__range_s":
			return use(varRange, glued), true
		case name == "__range_ms":
			return "($" + varRange + " * 1000)", true
		}
		_, known := g.values[name]
		g.used[name] = true
		return use(name, glued), known
	})
	return substitute(text, g.values)
}

// words writes a title or the name of a series.
func (g *grafana) words(text string) string {
	return clean(uses(text, func(name string, glued bool) (string, bool) {
		if now, ok := g.names[name]; ok && now != varWindow {
			return use(now, glued), true
		}
		value, ok := g.values[name]
		g.used[name] = true
		if value == varAll {
			value = "*"
		}
		return value, ok || strings.HasPrefix(name, "__")
	}))
}

// ——— Panels ———

// sections turns a dashboard into sections of widgets: what is under one title.
func (g *grafana) sections(d node) (out [][]part) {
	type section struct {
		title  string
		panels []node
	}
	list := []section{{}}
	if rows := d.at("rows").list(); len(rows) > 0 { // before Grafana 5
		y := 0.0
		// Grafana shows the titles of all rows or of none
		titles := slices.ContainsFunc(rows, func(r node) bool {
			return r.at("showTitle").yes() || r.at("collapse").yes() || r.at("repeat").str() != ""
		})
		for _, row := range rows {
			s := section{}
			if titles {
				s.title = row.at("title").str()
			}
			g.repeated(row)
			x, high := 0.0, 0.0
			for _, p := range row.at("panels").list() {
				w := p.at("span").or(12) * 2
				h := cmp.Or(p.at("height"), row.at("height"), node{250.0}).or(250) / 38
				if x+w > 24 {
					x, y, high = 0, y+high, 0
				}
				if m, ok := p.v.(map[string]any); ok {
					m["gridPos"] = map[string]any{"x": x, "y": y, "w": w, "h": h}
				}
				s.panels = append(s.panels, p)
				x, high = x+w, max(high, h)
			}
			y += high
			list = append(list, s)
		}
	}
	for _, p := range placed(d.at("panels").list()) {
		if p.at("type").str() == "row" {
			g.repeated(p)
			list = append(list, section{p.at("title").str(), placed(p.at("panels").list())})
			continue
		}
		list[len(list)-1].panels = append(list[len(list)-1].panels, p)
	}
	for _, s := range list {
		var parts []part
		kept := false
		for _, p := range s.panels {
			if p.at("repeatPanelId").v != nil { // a copy that Grafana made for one of the values
				continue
			}
			one := g.panel(p)
			one.x, one.y = p.at("gridPos", "x").or(0), p.at("gridPos", "y").or(0)
			one.w, one.h = p.at("gridPos", "w").or(12), p.at("gridPos", "h").or(8)
			parts, kept = append(parts, one), kept || one.widget != nil
		}
		arrange(parts)
		if title := cut(g.words(s.title), titleMax); title != "" && kept {
			parts = append([]part{{widget: &Widget{Type: typeHeading, Title: title, W: maxSide, H: 1, Data: Data{Mode: modeText}, Options: map[string]any{}}}}, parts...)
		}
		if len(parts) > 0 {
			out = append(out, parts)
		}
	}
	return out
}

func (g *grafana) repeated(row node) {
	if name := row.at("repeat").str(); name != "" {
		g.note("repeat", name, "")
	}
}

func placed(list []node) []node {
	slices.SortStableFunc(list, func(a, b node) int {
		return cmp.Or(cmp.Compare(a.at("gridPos", "y").or(0), b.at("gridPos", "y").or(0)), cmp.Compare(a.at("gridPos", "x").or(0), b.at("gridPos", "x").or(0)))
	})
	return list
}

var panelTypes = map[string]string{
	"timeseries": "timeseries", "graph": "timeseries", "stat": "stat", "singlestat": "stat", "gauge": "gauge", "bargauge": "bargauge",
	"piechart": "pie", "grafana-piechart-panel": "pie", "table": "table", "table-old": "table",
	"state-timeline": "statusgrid", "status-history": "statusgrid", "text": "text",
}

func (g *grafana) panel(p node) part {
	if uid := p.at("libraryPanel", "uid").str(); uid != "" {
		model := g.library.at(uid, "model")
		if !model.object() && p.at("type").str() == "" {
			return part{panel: &GrafanaPanel{Title: cmp.Or(p.at("title").str(), p.at("libraryPanel", "name").str()), Type: "library-panel", Result: "none", Notes: []GrafanaNote{{Code: "library"}}}}
		}
		if model.object() {
			p = model
		}
	}
	p = original(p)
	kind := p.at("type").str()
	r := &GrafanaPanel{Title: cut(g.words(p.at("title").str()), titleMax), Type: kind, Result: "none", Notes: []GrafanaNote{}}
	note := func(code, name, text string) {
		one := GrafanaNote{code, name, text}
		if !slices.Contains(r.Notes, one) {
			r.Notes = append(r.Notes, one)
		}
	}
	w := &Widget{Type: panelTypes[kind], Title: r.Title, Description: cut(g.words(p.at("description").str()), textMax)}
	switch {
	case kind == "singlestat" && p.at("gauge", "show").yes():
		w.Type = "gauge"
	case kind == "graph" && p.at("xaxis", "mode").str() == "series":
		w.Type = "bargauge"
	case kind == "graph" && p.at("xaxis", "mode").str() == "histogram":
		w.Type = ""
	}
	if w.Type == "" {
		note("type", kind, "")
		return part{panel: r}
	}
	if w.Type == "text" {
		text, plain := markdown(p)
		if plain {
			note("html", "", "")
		}
		if text = g.lines(text); text == "" {
			return part{panel: r}
		}
		w.Data, w.Options = Data{Mode: modeText}, map[string]any{"text": text}
	} else if !g.metrics(p, w, note) {
		return part{panel: r}
	}
	if name := p.at("repeat").str(); name != "" {
		note("repeat", name, "")
	}
	if from := cmp.Or(p.at("timeFrom").str(), p.at("timeShift").str()); from != "" {
		note("period", from, "")
	}
	if p.at("alert").object() {
		note("alert", "", "")
	}
	r.Title, r.Result = w.Title, "full"
	if len(r.Notes) > 0 {
		r.Result = "partial"
	}
	return part{widget: w, panel: r}
}

// original is a panel of an old type as it was before Grafana made a new one of it: the new one gets
// its settings only when somebody opens and saves it.
func original(p node) node {
	was := p.at("options", "__angularMigration")
	from := cmp.Or(was.at("autoMigrateFrom").str(), p.at("autoMigrateFrom").str())
	m, ok := p.v.(map[string]any)
	if from == "" || !ok {
		return p
	}
	out := maps.Clone(m)
	if old, ok := was.at("originalOptions").v.(map[string]any); ok {
		maps.Copy(out, old)
	}
	out["type"] = from
	return node{out}
}

func (g *grafana) lines(text string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.Repeat(" ", len(lines[i])-len(strings.TrimLeft(lines[i], " "))) + g.words(lines[i])
	}
	return cut(strings.TrimSpace(strings.Join(lines, "\n")), maxOptions/8)
}

var (
	reCode   = regexp.MustCompile(`(?is)<script.*?</script\s*>|<style.*?</style\s*>|<!--.*?-->`)
	reBreak  = regexp.MustCompile(`(?i)<(?:br|/p|/div|/li|/h[1-6]|/tr)\b[^>]*>`)
	reTag    = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	reImage  = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	reLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)[^)]*\)`)
	reBlanks = regexp.MustCompile(`\n\s*\n\s*(?:\n\s*)+`)
)

// markdown is the text of a panel without HTML.
func markdown(p node) (text string, plain bool) {
	text = cmp.Or(p.at("options", "content").str(), p.at("content").str())
	was := reImage.ReplaceAllString(text, "")
	text = reTag.ReplaceAllString(reBreak.ReplaceAllString(reCode.ReplaceAllString(was, ""), "\n"), "")
	plain = text != was
	text = reLink.ReplaceAllStringFunc(html.UnescapeString(text), func(link string) string {
		m := reLink.FindStringSubmatch(link)
		if m[1] == m[2] {
			return m[1]
		}
		return m[1] + " (" + m[2] + ")"
	})
	return reBlanks.ReplaceAllString(text, "\n\n"), plain
}

// source is the plugin that a query asks, empty if the file does not tell.
func (g *grafana) source(ds node) string {
	text := ds.str()
	if ds.object() {
		if kind := ds.at("type").str(); kind != "" && kind != "datasource" && !strings.HasPrefix(kind, "$") {
			return kind
		}
		text = ds.at("uid").str()
	}
	switch text {
	case "__expr__":
		return text
	case "-- Dashboard --", "-- Grafana --", "grafana":
		return "grafana"
	}
	if m := reUse.FindStringSubmatch(text); m != nil {
		name := m[1] + m[2] + m[3]
		return cmp.Or(g.inputs[name].at("pluginId").str(), g.sources[name])
	}
	if strings.HasPrefix(text, "${") { // the name of an input may have any characters
		return g.inputs[strings.Trim(text, "${}")].at("pluginId").str()
	}
	return ""
}

func promql(plugin string) bool {
	return plugin == "" || strings.Contains(plugin, "prometheus") || strings.HasPrefix(plugin, "victoriametrics") && !strings.Contains(plugin, "logs")
}

// metrics fills a widget that shows metrics and reports whether there is anything to show.
func (g *grafana) metrics(p node, w *Widget, note func(code, name, text string)) bool {
	field := p.at("fieldConfig", "defaults")
	unit := cmp.Or(field.at("unit").str(), p.at("format").str())
	if axes := p.at("yaxes").list(); len(axes) > 0 {
		unit = axes[0].at("format").str()
	} else if styles := p.at("styles").list(); p.at("type").str() == "table-old" || len(styles) > 0 {
		for _, s := range styles {
			if s.at("type").str() == "number" {
				unit = cmp.Or(unit, s.at("unit").str())
			}
		}
	}
	u, known := units[unit]
	if strings.HasPrefix(unit, "dateTime") || unit != "" && !known {
		note("unit", unit, "")
		u = units["none"]
	}
	if u.bits {
		note("bits", "", "")
	}

	more, foreign := 0, false
	for _, t := range p.at("targets").list() {
		if t.at("hide").yes() {
			continue
		}
		plugin := cmp.Or(g.source(t.at("datasource")), g.source(p.at("datasource")))
		expr := strings.TrimSpace(t.at("expr").str())
		switch {
		case plugin == "__expr__":
			note("math", "", "")
			continue
		case !promql(plugin):
			note("source", plugin, "")
			foreign = true
			continue
		case expr == "":
			continue
		case len(w.Data.Queries) == maxQueries:
			more++
			continue
		}
		expr, err := g.query(expr)
		if err != nil || len(expr) > maxQuery-100 {
			note("query", cmp.Or(t.at("refId").str(), "A"), "")
			continue
		}
		legend := t.at("legendFormat").str()
		if legend == "__auto" {
			legend = ""
		}
		w.Data.Queries = append(w.Data.Queries, Query{u.in(expr), cut(g.words(legend), textMax)})
	}
	if len(w.Data.Queries) == 0 {
		if !foreign {
			note("empty", "", "")
		}
		return false
	}
	if w.Data.Mode = modePromQL; more > 0 {
		note("queries", strconv.Itoa(maxQueries), strconv.Itoa(more))
	}
	if q := &w.Data.Queries[0]; q.Legend == "" && len(w.Data.Queries) == 1 && !strings.Contains(field.at("displayName").str(), "${__") {
		q.Legend = cut(g.words(field.at("displayName").str()), textMax)
	}
	// A number without a title has its name here
	if q := w.Data.Queries[0]; w.Title == "" && len(w.Data.Queries) == 1 && !strings.Contains(q.Legend, "{{") {
		w.Title = cut(q.Legend, titleMax)
	}
	g.look(p, w, u, note)
	return true
}

// look carries over how the data is shown.
func (g *grafana) look(p node, w *Widget, u unit, note func(code, name, text string)) {
	field, custom := p.at("fieldConfig", "defaults"), p.at("fieldConfig", "defaults", "custom")
	o := map[string]any{"unit": u.name, "decimals": any("")}
	if n, ok := cmp.Or(field.at("decimals"), p.at("decimals")).num(); ok && n >= 0 && n <= 6 {
		o["decimals"] = math.Round(n)
	}
	value := func(places ...node) any {
		for _, n := range places {
			if f, ok := n.num(); ok {
				return tidyNumber(f * u.mul / u.div)
			}
		}
		return ""
	}
	switch w.Type {
	case "timeseries":
		style := "line"
		switch stack := custom.at("stacking", "mode").str(); {
		case custom.at("drawStyle").str() == "bars" || p.at("bars").yes():
			style = "bars"
		case stack == "normal" || stack == "percent" || p.at("stack").yes():
			style = "stacked"
		case max(custom.at("fillOpacity").or(0), 10*p.at("fill").or(0)) >= 30:
			style = "area"
		}
		o["style"], o["color"] = style, nil
		o["legend"] = p.at("options", "legend", "showLegend").v != false && p.at("options", "legend", "displayMode").str() != "hidden" && p.at("legend", "show").v != false
	default:
		o["reducer"] = "last"
		how := p.at("valueName").str()
		if calcs := p.at("options", "reduceOptions", "calcs").list(); len(calcs) > 0 {
			how = calcs[0].str()
		}
		if now, ok := reducers[how]; ok {
			o["reducer"] = now
		} else if how != "" {
			note("reducer", how, "")
		}
	}
	switch w.Type {
	case "stat":
		o["sparkline"], o["color"] = p.at("options", "graphMode").str() == "area" || p.at("sparkline", "show").yes(), nil
	case "gauge":
		o["min"], o["max"] = value(field.at("min"), p.at("gauge", "minValue")), value(field.at("max"), p.at("gauge", "maxValue"))
	case "bargauge":
		o["limit"], o["sort"], o["color"] = 20.0, "desc", nil
	case "table":
		o["sparkline"], o["limit"] = false, 50.0
	case "pie":
		o["limit"] = 8.0
	}
	if w.Type != "pie" {
		thr, ok := thresholds(p, w.Type, u)
		if o["thresholds"] = thr; !ok {
			note("thresholds", "", "")
		}
	}
	w.Options = o

	var changes []string
	for _, t := range p.at("transformations").list() {
		if !t.at("disabled").yes() {
			changes = append(changes, t.at("id").str())
		}
	}
	if len(changes) > 0 {
		note("transform", strings.Join(slices.Compact(changes), ", "), "")
	}
	for _, one := range p.at("fieldConfig", "overrides").list() {
		for _, prop := range one.at("properties").list() {
			if slices.Contains([]string{"unit", "displayName", "custom.transform", "min", "max", "thresholds", "mappings", "decimals"}, prop.at("id").str()) {
				note("overrides", "", "")
			}
		}
	}
	for _, one := range p.at("seriesOverrides").list() {
		if one.at("transform").v != nil || one.at("yaxis").or(1) != 1 {
			note("overrides", "", "")
		}
	}
	words := false
	for _, one := range slices.Concat(field.at("mappings").list(), p.at("valueMaps").list(), p.at("rangeMaps").list()) {
		// "N/A" where there is no data is not about words
		nothing := one.at("value").str() == "null" || one.at("from").str() == "null" || strings.HasPrefix(one.at("options", "match").str(), "null")
		words = words || !nothing
	}
	if words {
		note("mapping", "", "")
	}
}

var reducers = map[string]string{
	"last": "last", "lastNotNull": "last", "current": "last", "mean": "avg", "avg": "avg", "max": "max", "min": "min",
}

// unit is a unit of Kazami and how to come to it from the one of Grafana.
type unit struct {
	name     string
	mul, div float64
	bits     bool
}

func (u unit) in(expr string) string {
	if u.mul == u.div {
		return expr
	}
	if strings.Contains(expr, "#") { // it may end with a comment
		expr += "\n"
	}
	if u.mul != 1 {
		return "(" + expr + ") * " + node{u.mul}.str()
	}
	return "(" + expr + ") / " + node{u.div}.str()
}

func tidyNumber(f float64) float64 { return math.Round(f*1e6) / 1e6 }

var units = func() map[string]unit {
	out := map[string]unit{"": {"auto", 1, 1, false}, "percentunit": {"percent", 100, 1, false}}
	add := func(name string, mul, div float64, bits bool, list string) {
		for one := range strings.FieldsSeq(list) {
			out[one] = unit{name, mul, div, bits}
		}
	}
	add("none", 1, 1, false, "none short sishort string locale bool")
	add("percent", 1, 1, false, "percent humidity")
	add("celsius", 1, 1, false, "celsius")
	add("bytes", 1, 1, false, "bytes decbytes")
	add("bytes", 1, 8, true, "bits decbits")
	add("bytes_rate", 1, 1, false, "Bps binBps")
	add("bytes_rate", 1, 8, true, "bps binbps")
	for i, k := range []string{"k", "m", "g", "t"} {
		two, ten := math.Pow(1024, float64(i+1)), math.Pow(1000, float64(i+1))
		big := strings.ToUpper(k)
		add("bytes", two, 1, false, k+"bytes")
		add("bytes", ten, 1, false, "dec"+k+"bytes")
		add("bytes_rate", two, 1, false, big+"iBs")
		add("bytes_rate", ten, 1, false, big+"Bs")
		add("bytes_rate", two/8, 1, true, big+"ibits")
		add("bytes_rate", ten/8, 1, true, big+"bits")
	}
	add("seconds", 1, 1, false, "s dtdurations dthms clocks")
	add("seconds", 1, 1e3, false, "ms dtdurationms clockms")
	add("seconds", 1, 1e6, false, "µs")
	add("seconds", 1, 1e9, false, "ns")
	add("seconds", 60, 1, false, "m")
	add("seconds", 3600, 1, false, "h")
	add("seconds", 86400, 1, false, "d")
	add("per_sec", 1, 1, false, "ops reqps rps wps iops pps eps cps mps recps rowsps")
	return out
}()

// ——— Thresholds ———

const (
	levelOK = iota
	levelWarn
	levelCrit
)

var reNumbers = regexp.MustCompile(`[0-9.]+`)

// severity tells what a color means: people use green, yellow and red for it.
func severity(color string) int {
	color = strings.ToLower(color)
	switch {
	case strings.Contains(color, "red"):
		return levelCrit
	case strings.Contains(color, "orange") || strings.Contains(color, "yellow"):
		return levelWarn
	}
	var c [3]float64
	if code := strings.TrimPrefix(color, "#"); code != color && len(code) >= 6 {
		n, err := strconv.ParseUint(code[:6], 16, 32)
		if err != nil {
			return levelOK
		}
		c = [3]float64{float64(n >> 16), float64(n >> 8 & 255), float64(n & 255)}
	} else if found := reNumbers.FindAllString(color, 3); strings.HasPrefix(color, "rgb") && len(found) == 3 {
		for i := range c {
			c[i], _ = strconv.ParseFloat(found[i], 64)
		}
	}
	top, low := slices.Max(c[:]), slices.Min(c[:])
	if top-low < 40 || c[0] < top { // grey, green or blue
		return levelOK
	}
	switch hue := 60 * (c[1] - c[2]) / (top - low); {
	case hue < 20 && hue > -30:
		return levelCrit
	case hue >= 20 && hue < 65:
		return levelWarn
	}
	return levelOK
}

// thresholds are the two of Kazami, false if the colors of Grafana do not fit in them.
func thresholds(p node, kind string, u unit) (map[string]any, bool) {
	out := map[string]any{"warn": "", "crit": "", "mode": "above"}
	type step struct {
		at    float64
		level int
	}
	var steps []step
	field := p.at("fieldConfig", "defaults")
	if old := p.at("thresholds").list(); kind == "timeseries" && len(old) > 0 {
		for _, t := range old {
			key := map[string]string{"critical": "crit", "warning": "warn"}[t.at("colorMode").str()]
			if at, ok := t.at("value").num(); ok && key != "" {
				if out[key] = tidyNumber(at * u.mul / u.div); t.at("op").str() == "lt" {
					out["mode"] = "below"
				}
			}
		}
		return out, true
	}
	if text, ok := p.at("thresholds").v.(string); ok {
		if colors := p.at("colors").list(); text != "" && len(colors) > 0 && (p.at("colorValue").yes() || p.at("colorBackground").yes() || p.at("gauge", "show").yes()) {
			steps = append(steps, step{0, severity(colors[0].str())})
			for i, one := range strings.Split(text, ",") {
				if at, ok := (node{one}).num(); ok && i+1 < len(colors) {
					steps = append(steps, step{at, severity(colors[i+1].str())})
				}
			}
		}
	} else {
		how := field.at("custom", "thresholdsStyle", "mode").str()
		if kind == "timeseries" && (how == "" || how == "off") || p.at("options", "colorMode").str() == "none" {
			return out, true
		}
		for i, s := range field.at("thresholds", "steps").list() {
			at, ok := s.at("value").num()
			if i > 0 && !ok {
				continue
			}
			if field.at("thresholds", "mode").str() == "percentage" {
				low := field.at("min").or(0)
				top, ok := field.at("max").num()
				if !ok && u.name != "percent" {
					return out, false
				} else if !ok {
					top = 100 / u.mul
				}
				at = low + at*(top-low)/100
			}
			steps = append(steps, step{at, severity(s.at("color").str())})
		}
	}
	if len(steps) < 2 {
		return out, true
	}
	up, down := true, true
	for i := 1; i < len(steps); i++ {
		up, down = up && steps[i].level >= steps[i-1].level, down && steps[i].level <= steps[i-1].level
	}
	if up == down { // all of one color, or a mix
		return out, up
	}
	if up {
		for _, s := range steps[1:] {
			key := []string{"", "warn", "crit"}[s.level]
			if key != "" && s.level > steps[0].level && out[key] == "" {
				out[key] = tidyNumber(s.at * u.mul / u.div)
			}
		}
		return out, steps[0].level == levelOK
	}
	out["mode"] = "below"
	for _, one := range []struct {
		key   string
		level int
	}{{"warn", levelWarn}, {"crit", levelCrit}} {
		if !slices.ContainsFunc(steps, func(s step) bool { return s.level == one.level }) {
			continue
		}
		i := slices.IndexFunc(steps, func(s step) bool { return s.level < one.level })
		if i < 0 {
			return out, false
		}
		at := steps[i].at * u.mul / u.div
		// Grafana means "less than" and Kazami "not more than": it matters when things are counted.
		if at == math.Trunc(at) && at > 0 && at <= 10 && (u.name == "none" || u.name == "auto") {
			at--
		}
		out[one.key] = tidyNumber(at)
	}
	return out, true
}
