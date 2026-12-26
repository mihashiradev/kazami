package dashboards

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
)

func TestRenameInQuery(t *testing.T) {
	answers := map[string]string{"host web-1": "pg.eu", "host db.1": "all", "project shop": "store", "service api": `a"b`, "container x": "all", "source nginx": "caddy"}
	fn := rename(func(_ int, kind, name, _ string) string {
		if to := answers[kind+" "+name]; to != "" {
			return to
		}
		return name
	})
	for _, c := range []struct{ query, want string }{
		{`up{host="web-1"}`, `up{host="pg.eu"}`},
		{`up{host = 'web-1', x="web-1"}`, `up{host = "pg.eu", x="web-1"}`},
		{`up{host=~"web-1|web-2"}`, `up{host=~"pg\\.eu|web-2"}`},
		{`up{host=~"db\\.1"}`, `up{host=~".*"}`},
		{"up{host=~`db\\.1|web-1`}", `up{host=~".*"}`},
		{`up{host="db.1"} / x{host="db.1", project="shop"}`, `up{host=~".*"} / x{host=~".*", project="store"}`},
		{`up{host!="web-1", host!~"web-1"}`, `up{host!="web-1", host!~"web-1"}`},
		{`up{host=~"$host"} or up{host="web-2"}`, `up{host=~"$host"} or up{host="web-2"}`},
		{`up{job="api"} or up{service="api"}`, `up{job="a\"b"} or up{service="a\"b"}`},
		{`sum(rate(c{container="x",source="nginx"}[$window]))`, `sum(rate(c{container=~".*",source="caddy"}[$window]))`},
		{"up # host=\"web-1\"\n+ up{host=\"web-1\"}", "up # host=\"web-1\"\n+ up{host=\"pg.eu\"}"},
		{`label_replace(up, "host", "web-1", "a", "")`, `label_replace(up, "host", "web-1", "a", "")`},
		{`up{host="web-1`, `up{host="web-1`},
	} {
		require.Equal(t, c.want, fn.query(0, c.query), c.query)
	}
}

func TestRenameInDashboard(t *testing.T) {
	in := DashboardInput{
		Variables: []Variable{{Name: "h", Source: "host", Default: "web"}, {Name: "s", Source: "service", Default: "all"}, {Name: "p", Source: "project"}},
		Widgets: []Widget{
			{Type: "stat", Data: Data{Mode: modePreset, Preset: &presets.Widget{ID: "host_cpu", Project: "shop", Host: "$h"}}},
			{Type: "stat", Data: Data{Mode: modeCount, Count: &telemetry.LogChoice{Query: `error host:web name:nginx,"a b" -host:web | count by host`, Host: []string{"web", "db"}, Name: []string{"$n"}}}},
			{Type: "alerts", Data: Data{Mode: "alerts"}, Options: map[string]any{"project": "shop"}},
			{Type: "logs", Data: Data{Mode: "logs"}, Options: map[string]any{"host": "web"}},
			{Type: "text", Data: Data{Mode: "text"}, Options: map[string]any{"text": "web shop"}},
		},
	}
	seen := map[string][]int{}
	rename(func(at int, kind, name, _ string) string {
		seen[kind+" "+name] = append(seen[kind+" "+name], at)
		return map[string]string{"web": "all", "nginx": "caddy", "shop": "all"}[name] + map[string]string{"db": "db", "a b": "a b"}[name]
	}).dashboard(&in)
	require.Equal(t, map[string][]int{"host web": {-1, 1, 1, 3}, "project shop": {0, 2}, "host db": {1}, "source nginx": {1}, "source a b": {1}}, seen, "every name of a list")
	require.Equal(t, varAll, in.Variables[0].Default)
	require.Equal(t, presets.Widget{ID: "host_cpu", Project: varAll, Host: "$h"}, *in.Widgets[0].Data.Preset)
	require.Equal(t, telemetry.LogChoice{Query: `error name:caddy,"a b" -host:web | count by host`, Name: []string{"$n"}}, *in.Widgets[1].Data.Count)
	require.Equal(t, varAll, in.Widgets[2].Options["project"])
	require.Empty(t, in.Widgets[3].Options["host"], "empty means all hosts here")
	require.Equal(t, "web shop", in.Widgets[4].Options["text"])
}

func TestKnownNames(t *testing.T) {
	list := []string{"web-1", "db.eu"}
	require.True(t, known(list, "web-1", ""))
	require.False(t, known(list, "web-2", ""))
	require.True(t, known(list, "web-.*", "web-.*"))
	require.False(t, known(list, "api-.*", "api-.*"))
	require.True(t, known(list, "db.eu", `db\.eu`))
	require.False(t, known(list, "web", "web"))
	require.True(t, known(list, "(", "("), "the widget itself tells about a mistake")
}

func TestFileReasons(t *testing.T) {
	widget := `{"id":"a","type":"stat","title":"CPU","description":"","w":3,"h":2,"data":{"mode":"preset","preset":{"id":"host_cpu"}},"options":{}}`
	file := func(change ...string) string {
		text := `{"kazami":"dashboards","version":1,"dashboards":[{"title":"Shop","widgets":[` + widget + `]}]}`
		return strings.NewReplacer(change...).Replace(text)
	}
	for _, c := range []struct {
		text, key string
		params    map[string]any
	}{
		{file(), "", nil},
		{`{"title":"Grafana","panels":[]}`, "err.fileOther", nil},
		{`{"kazami":"dashboards","version":1,"dashboards":[]}`, "err.fileOther", nil},
		{`[]`, "err.fileOther", nil},
		{file(`"version":1`, `"version":2,"new":{}`), "err.fileNewer", map[string]any{"version": 2, "known": 1}},
		{file(`"version":1`, `"version":1,"new":{}`), "err.fileTop", map[string]any{"field": "new"}},
		{file(`"title":"Shop"`, `"title":"Shop","folder":"x"`), "err.fileField", map[string]any{"title": "Shop", "field": "folder"}},
		{file(`"w":3`, `"w":3,"x":1`), "err.fileField", map[string]any{"title": "Shop", "field": "x"}},
		{file(`"w":3`, `"w":"wide"`), "err.fileWrong", map[string]any{"title": "Shop", "field": "widgets.0.w"}},
		{file(`"w":3`, `"w":30`), "err.fileWrong", map[string]any{"title": "Shop", "field": "widgets.0.w"}},
		{file(`"stat"`, `"heatmap"`), "err.fileType", map[string]any{"title": "Shop", "widget": "CPU", "type": "heatmap"}},
		{file(`host_cpu`, `host_fan`), "err.filePreset", map[string]any{"title": "Shop", "widget": "CPU", "id": "host_fan"}},
		{file(widget, strings.TrimSuffix(strings.Repeat(widget+",", 61), ",")), "err.fileWidgets", map[string]any{"title": "Shop", "n": 60}},
		{file(`"CPU"`, `"`+strings.Repeat("x", maxFile)+`"`), "err.fileBig", nil},
	} {
		var f DashboardFile
		require.NoError(t, f.UnmarshalJSON([]byte(c.text)))
		err := f.check()
		if c.key == "" {
			require.NoError(t, err)
			require.Equal(t, "dashboard", f.Dashboards[0].Icon, "a file written by hand may leave it out")
			continue
		}
		bad := refusal(t, err)
		require.Equal(t, c.key, bad.Message.Key)
		require.Equal(t, c.params, bad.Message.Params)
	}
}

func refusal(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var bad *apperr.Error
	require.ErrorAs(t, err, &bad)
	return bad
}
