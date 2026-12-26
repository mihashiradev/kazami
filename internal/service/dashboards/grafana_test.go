package dashboards

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// answer is what the demo has to make of the same file, see tools/grafana-check.mjs.
type answer struct {
	Dashboards []DashboardInput `json:"dashboards"`
	Reports    []*GrafanaReport `json:"reports"`
}

func grafanaFile(t *testing.T, raw []byte) answer {
	t.Helper()
	var f DashboardFile
	require.NoError(t, json.Unmarshal(raw, &f))
	require.NoError(t, f.check())
	require.Len(t, f.reports, len(f.Dashboards))
	return answer{f.Dashboards, f.reports}
}

// KAZAMI_UPDATE=1 writes the answers anew.
func TestGrafanaFiles(t *testing.T) {
	files, err := filepath.Glob("testdata/grafana/*.json")
	require.NoError(t, err)
	got := map[string]answer{}
	for _, name := range files {
		if strings.HasSuffix(name, ".want.json") {
			continue
		}
		raw, err := os.ReadFile(name)
		require.NoError(t, err)
		one := grafanaFile(t, raw)
		got[filepath.Base(name)] = one
		now, err := json.MarshalIndent(one, "", "  ")
		require.NoError(t, err)
		want := strings.TrimSuffix(name, ".json") + ".want.json"
		if os.Getenv("KAZAMI_UPDATE") != "" {
			require.NoError(t, os.WriteFile(want, append(now, '\n'), 0o644))
		}
		was, err := os.ReadFile(want)
		require.NoError(t, err)
		require.JSONEq(t, string(was), string(now), name)
	}
	require.Equal(t, got["classic.json"], got["v2.json"], "Grafana wrote the second file from the first one")

	d, report := got["classic.json"].Dashboards[0], got["classic.json"].Reports[0]
	byTitle := map[string]GrafanaPanel{}
	for _, p := range report.Panels {
		byTitle[p.Title] = p
	}
	require.Equal(t, "none", byTitle["Latency"].Result)
	require.Equal(t, GrafanaNote{Code: "type", Name: "heatmap"}, byTitle["Latency"].Notes[0])
	require.Equal(t, GrafanaNote{Code: "source", Name: "loki"}, byTitle["Errors in logs"].Notes[0])
	require.Equal(t, "full", byTitle["Memory"].Result)
	require.Equal(t, []Variable{{Name: "host", Label: "Host", Source: "label", Default: "all", LabelName: "host", Match: "host_up"}}, d.Variables)
	for _, w := range d.Widgets {
		if w.Title == "Memory" {
			require.Equal(t, `(avg(host_memory_usage_percent{host=~"$host"}) / 100) * 100`, w.Data.Queries[0].Expr)
			require.Equal(t, map[string]any{"warn": 80.0, "crit": 90.0, "mode": "above"}, w.Options["thresholds"])
		}
	}
}

func dashboardOfPanels(t *testing.T, variables string, panels ...string) answer {
	t.Helper()
	return grafanaFile(t, []byte(`{"title":"T","templating":{"list":[`+variables+`]},"panels":[`+strings.Join(panels, ",")+`]}`))
}

func TestGrafanaVariables(t *testing.T) {
	got := dashboardOfPanels(t, `
		{"name":"job","type":"query","query":"query_result(up{x=\"1\"})","regex":"/.*job=\"([^\"]+)/"},
		{"name":"window","type":"query","query":"label_values(up{job=~\"$job\"}, instance)","regex":"/web.*/","multi":true},
		{"name":"step","type":"interval","query":"1m,5m"},
		{"name":"mode","type":"custom","query":"Idle : idle, User : user"},
		{"name":"every","type":"custom","query":"a,b","includeAll":true},
		{"name":"who","type":"query","query":"metrics(x)"},
		{"name":"unused","type":"constant","query":"x"}`,
		`{"type":"timeseries","title":"[[mode]] of ${window}","targets":[
			{"expr":"rate(x_total{mode=\"$mode\",every=\"$every\",who!=\"${who}\",i=~\"${window:regex}\"}[$step]) + $__range_s"},
			{"expr":"${mode}_total{a=~\"$job-x\"}[$__rate_interval]"}]}`)
	d := got.Dashboards[0]
	require.Equal(t, []Variable{
		{Name: "job", Source: "label", LabelName: "job", Match: `up{x="1"}`},
		{Name: "v_window", Source: "label", LabelName: "instance", Match: `up{job=~"$job"}`},
	}, d.Variables)
	require.Equal(t, "idle of $v_window", d.Widgets[0].Title)
	require.Equal(t, `rate(x_total{mode="idle",every=~".*",who!~".*",i=~"$v_window"}[$window]) + $range`, d.Widgets[0].Data.Queries[0].Expr)
	require.Equal(t, `idle_total{a=~"$job-x"}[$window]`, d.Widgets[0].Data.Queries[1].Expr)
	require.Equal(t, []GrafanaNote{{"filter", "window", ""}, {"multi", "window", ""}, {"interval", "step", ""}, {"fixed", "mode", "idle"}, {"fixed", "every", "all"}, {"dropped", "who", ""}}, got.Reports[0].Notes)
}

func TestGrafanaThresholds(t *testing.T) {
	stat := func(unit, steps string) string {
		return `{"type":"stat","targets":[{"expr":"x"}],"fieldConfig":{"defaults":{"unit":"` + unit + `","thresholds":{"steps":[` + steps + `]}}}}`
	}
	got := dashboardOfPanels(t, "",
		stat("percentunit", `{"color":"green","value":null},{"color":"#EAB839","value":0.7},{"color":"rgba(245, 54, 54, 0.9)","value":0.9}`),
		stat("none", `{"color":"red","value":null},{"color":"green","value":1}`),
		stat("s", `{"color":"dark-red","value":null},{"color":"yellow","value":60},{"color":"#299c46","value":3600}`),
		stat("none", `{"color":"red","value":null},{"color":"green","value":10},{"color":"red","value":20}`),
		stat("none", `{"color":"blue","value":null}`))
	want := []map[string]any{
		{"warn": 70.0, "crit": 90.0, "mode": "above"},
		{"warn": "", "crit": 0.0, "mode": "below"}, // one is good, so only zero is bad
		{"warn": 3600.0, "crit": 60.0, "mode": "below"},
		{"warn": "", "crit": "", "mode": "above"},
		{"warn": "", "crit": "", "mode": "above"},
	}
	for i, w := range got.Dashboards[0].Widgets {
		require.Equal(t, want[i], w.Options["thresholds"], i)
	}
	require.Equal(t, []GrafanaNote{{Code: "thresholds"}}, got.Reports[0].Panels[3].Notes)
}

// Nothing leaves a hole on the page, whatever stood in Grafana and whatever was lost.
func TestGrafanaGrid(t *testing.T) {
	panel := func(kind string, x, y, w, h int) string {
		raw, err := json.Marshal(map[string]any{"type": kind, "targets": []any{map[string]any{"expr": "x"}}, "gridPos": map[string]any{"x": x, "y": y, "w": w, "h": h}})
		require.NoError(t, err)
		return string(raw)
	}
	var many []string
	for i := range 8 {
		many = append(many, panel("stat", i*3, 0, 3, 4))
	}
	for name, c := range map[string]struct {
		panels []string
		widths []int64
	}{
		"numbers too narrow for one row":   {many, []int64{3, 3, 3, 3, 3, 3, 3, 3}},
		"a chart gets the place of a lost": {[]string{panel("timeseries", 0, 0, 12, 8), panel("heatmap", 12, 0, 12, 8)}, []int64{12}},
		"a number does not":                {[]string{panel("stat", 0, 0, 6, 4), panel("heatmap", 6, 0, 18, 4)}, []int64{3}},
		"three of four numbers":            {[]string{panel("stat", 0, 0, 6, 4), panel("stat", 6, 0, 6, 4), panel("news", 12, 0, 6, 4), panel("stat", 18, 0, 6, 4)}, []int64{4, 4, 4}},
		"thirds":                           {[]string{panel("graph", 0, 0, 8, 8), panel("graph", 8, 0, 8, 8), panel("graph", 16, 0, 8, 8)}, []int64{4, 4, 4}},
		"numbers beside a chart":           {[]string{panel("graph", 0, 0, 18, 10), panel("stat", 18, 0, 6, 5), panel("stat", 18, 5, 6, 5)}, []int64{9, 3, 3}},
	} {
		var got []int64
		for _, w := range dashboardOfPanels(t, "", c.panels...).Dashboards[0].Widgets {
			got = append(got, w.W)
		}
		require.Equal(t, c.widths, got, name)
	}
}

func TestGrafanaParts(t *testing.T) {
	var panels []string
	for i := range 4 {
		panels = append(panels, `{"type":"row","title":"Row","gridPos":{"y":`+string(rune('0'+i))+`}}`)
		for range 25 {
			panels = append(panels, `{"type":"timeseries","targets":[{"expr":"x"}],"gridPos":{"y":`+string(rune('0'+i))+`,"x":1}}`)
		}
	}
	got := dashboardOfPanels(t, "", panels...)
	require.Len(t, got.Dashboards, 2)
	require.Equal(t, "T (2/2)", got.Dashboards[1].Title)
	for i, d := range got.Dashboards {
		require.Len(t, d.Widgets, 52, "a section is not broken")
		require.Equal(t, typeHeading, d.Widgets[0].Type)
		require.Len(t, got.Reports[i].Panels, 50)
		require.Equal(t, "parts", got.Reports[i].Notes[0].Code)
	}
}

// A file may have anything in it.
func FuzzGrafana(f *testing.F) {
	for _, name := range []string{"classic", "v2"} {
		raw, err := os.ReadFile("testdata/grafana/" + name + ".json")
		require.NoError(f, err)
		f.Add(raw)
	}
	f.Add([]byte(`{"panels":[{"type":"graph","gridPos":{"x":-5,"y":"1","w":1e9},"targets":[1,{"expr":"$"}],"libraryPanel":{"uid":"a"}}],"templating":{"list":[{"name":"9","type":"query","query":"label_values(a)"}]}}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		var file DashboardFile
		if json.Unmarshal(raw, &file) != nil {
			return
		}
		if err := file.check(); len(file.reports) > 0 {
			require.NoError(t, err)
			_, err = json.Marshal(file.Dashboards)
			require.NoError(t, err)
		}
	})
}
