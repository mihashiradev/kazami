package dashboards

import (
	"cmp"
	"math"
	"strings"
)

// The schema V2 of Grafana keeps panels apart from their places. Here such a dashboard gets the shape
// of the older one, so everything else is written once.

type object = map[string]any

func classic(d node) node {
	out := object{"title": d.at("title").str(), "description": d.at("description").str(), "tags": d.at("tags").v, "links": d.at("links").v}
	var vars, notes []any
	for _, v := range d.at("variables").list() {
		spec, kind := v.at("spec"), strings.ToLower(strings.TrimSuffix(v.at("kind").str(), "Variable"))
		one := object{"type": kind, "query": spec.at("query").v}
		for _, key := range []string{"name", "label", "multi", "includeAll", "current", "regex", "definition"} {
			one[key] = spec.at(key).v
		}
		switch kind {
		case "text":
			one["type"] = "textbox"
		case "datasource":
			one["query"] = spec.at("pluginId").v
		case "query":
			q := spec.at("query", "spec")
			one["query"] = cmp.Or(q.at("query").str(), q.at("__legacyStringValue").str(), spec.at("definition").str())
		}
		vars = append(vars, one)
	}
	for _, a := range d.at("annotations").list() {
		notes = append(notes, object{"builtIn": a.at("spec", "builtIn").v})
	}
	out["templating"], out["annotations"] = object{"list": vars}, object{"list": notes}
	l := &layoutV2{elements: d.at("elements")}
	l.add(d.at("layout"), "")
	out["panels"] = l.panels
	return node{out}
}

type layoutV2 struct {
	elements node
	panels   []any
	y        float64 // where the next layout begins
}

func (l *layoutV2) add(layout node, title string) {
	spec := layout.at("spec")
	switch layout.at("kind").str() {
	case "RowsLayout":
		for _, row := range spec.at("rows").list() {
			l.group(row, title, !row.at("spec", "hideHeader").yes())
		}
	case "TabsLayout":
		for _, tab := range spec.at("tabs").list() {
			l.group(tab, title, true)
		}
	case "AutoGridLayout":
		most := int(min(24, max(1, spec.at("maxColumnCount").or(3))))
		w := math.Floor(24 / float64(most))
		h := map[string]float64{"short": 5, "tall": 14}[spec.at("rowHeightMode").str()]
		if h == 0 {
			h = 9
		}
		items := spec.at("items").list()
		for i, item := range items {
			l.panel(item, float64(i%most)*w, l.y+float64(i/most)*h, w, h)
		}
		l.y += math.Ceil(float64(len(items))/float64(most)) * h
	default: // GridLayout
		bottom, items := l.y, spec.at("items").list()
		top := math.Inf(1) // Grafana itself writes rows that begin below or above zero
		for _, item := range items {
			top = min(top, item.at("spec", "y").or(0))
		}
		for _, item := range items {
			s := item.at("spec")
			y, h := l.y+s.at("y").or(0)-top, s.at("height").or(8)
			l.panel(item, s.at("x").or(0), y, s.at("width").or(12), h)
			bottom = max(bottom, y+h)
		}
		l.y = bottom
	}
}

func (l *layoutV2) group(one node, above string, shown bool) {
	spec := one.at("spec")
	title := ""
	if shown {
		title = spec.at("title").str()
	}
	if above != "" && title != "" {
		title = above + " · " + title
	}
	title = cmp.Or(title, above)
	inner := spec.at("layout")
	if kind := inner.at("kind").str(); kind != "RowsLayout" && kind != "TabsLayout" {
		l.panels = append(l.panels, object{"type": "row", "title": title, "repeat": spec.at("repeat", "value").v, "gridPos": object{"x": 0.0, "y": l.y, "w": 24.0, "h": 1.0}})
		l.y++
	}
	l.add(inner, title)
}

func (l *layoutV2) panel(item node, x, y, w, h float64) {
	one := l.elements.at(item.at("spec", "element", "name").str())
	spec := one.at("spec")
	out := object{"title": spec.at("title").str(), "description": spec.at("description").str(), "gridPos": object{"x": x, "y": y, "w": w, "h": h}, "repeat": item.at("spec", "repeat", "value").v}
	l.panels = append(l.panels, out)
	if one.at("kind").str() == "LibraryPanel" {
		out["libraryPanel"] = spec.at("libraryPanel").v
		return
	}
	viz, data := spec.at("vizConfig"), spec.at("data", "spec")
	// The first versions of V2 had the name of the plugin in kind
	out["type"] = cmp.Or(viz.at("group").str(), viz.at("kind").str())
	out["options"], out["fieldConfig"] = viz.at("spec", "options").v, viz.at("spec", "fieldConfig").v
	out["timeFrom"], out["timeShift"] = data.at("queryOptions", "timeFrom").v, data.at("queryOptions", "timeShift").v
	var targets, changes []any
	for _, q := range data.at("queries").list() {
		s, query := q.at("spec"), q.at("spec", "query")
		plugin := cmp.Or(query.at("group").str(), query.at("kind").str())
		if plugin == "DataQuery" {
			plugin = ""
		}
		target := object{"refId": s.at("refId").v, "hide": s.at("hidden").v, "datasource": object{"type": plugin, "uid": query.at("datasource", "name").v}}
		for _, key := range []string{"expr", "legendFormat"} {
			target[key] = query.at("spec", key).v
		}
		targets = append(targets, target)
	}
	for _, t := range data.at("transformations").list() {
		changes = append(changes, object{"id": cmp.Or(t.at("group").str(), t.at("spec", "id").str(), t.at("kind").str()), "disabled": t.at("spec", "disabled").v})
	}
	out["targets"], out["transformations"] = targets, changes
}
