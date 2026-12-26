package ai

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var testLinks = linker{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), loc: time.FixedZone("x", 2*3600)}

const sample = "The container **api** runs out of memory.\nIt was killed 4 times.\n\n" +
	"```metrics\n{\"title\":\"Values\",\"rows\":[{\"label\":\"Memory\",\"value\":\"498 MB\",\"tone\":\"bad\",\"link\":\"container:web-01/api\"},{\"label\":\"CPU\",\"value\":\"3%\",\"tone\":\"odd\",\"link\":\"https://evil.example\"}]}\n```\n" +
	"## What is going on\n- Killed at `14:05`\n  with the code 137\n- See [the docs](https://evil.example)\n1. Raise the limit\n2. Restart\n\n" +
	"```verdict\n{\"title\":\"Verdict\",\"rows\":[{\"area\":\"Memory\",\"status\":\"crit\",\"rating\":\"Low\",\"reason\":\"512 MB\"},{\"area\":\"CPU\",\"status\":\"??\"}]}\n```\n" +
	"```bash\ndocker update --memory 1g api\n```\n---\n" +
	"```next\n[{\"label\":\"Logs\",\"link\":\"logs:host=web-01&name=api&level=error&from=-1h\"},{\"label\":\"More\",\"question\":\"And web-02?\"},{\"label\":\"Bad\",\"link\":\"javascript:alert(1)\"}]\n```"

func TestParse(t *testing.T) {
	blocks := parse(sample, testLinks)
	raw, err := json.Marshal(blocks)
	require.NoError(t, err)
	require.JSONEq(t, `[
		{"type":"text","text":"The container **api** runs out of memory. It was killed 4 times."},
		{"type":"metrics","title":"Values","metrics":[
			{"label":"Memory","value":"498 MB","change":"","tone":"bad","link":{"path":"/hosts/web-01/containers/api"}},
			{"label":"CPU","value":"3%","change":"","tone":"neutral","link":null}]},
		{"type":"heading","text":"What is going on"},
		{"type":"bullets","points":["Killed at `+"`14:05`"+` with the code 137","See the docs"]},
		{"type":"bullets","ordered":true,"points":["Raise the limit","Restart"]},
		{"type":"verdict","title":"Verdict","areas":[
			{"area":"Memory","status":"crit","rating":"Low","reason":"512 MB"},{"area":"CPU","status":"warn","rating":"","reason":""}]},
		{"type":"code","text":"docker update --memory 1g api"},
		{"type":"next","next":[
			{"label":"Logs","link":{"path":"/logs","query":{"host":"web-01","name":"api","level":"error","from":"1797937200000","to":"1797940800000"}}},
			{"label":"More","question":"And web-02?"}]}
	]`, string(raw))

	// A text on its way never shows raw JSON and never fails.
	for i := range sample {
		for _, b := range parse(sample[:i], testLinks) {
			require.NotContains(t, b.Text, `"rows"`)
			require.NotContains(t, b.Text, "```")
		}
	}
	require.Empty(t, parse("```metrics\nnot json\n```\n```next\n[]\n```\n***\n", testLinks))
	table := parse("| Host | CPU |\n|---|:-:|\n| web-01 | 80% |", testLinks)
	require.Equal(t, []Block{{Type: "bullets", Points: []string{"Host · CPU", "web-01 · 80%"}}}, table)
}

func FuzzParse(f *testing.F) {
	f.Add(sample)
	f.Add("```\n```\n- \n1. a\n  b")
	f.Fuzz(func(t *testing.T, text string) {
		for _, b := range parse(text, testLinks) {
			for _, link := range []*Link{first(b.Metrics)} {
				require.True(t, link == nil || strings.HasPrefix(link.Path, "/") && !strings.HasPrefix(link.Path, "//"))
			}
		}
	})
}

func first(rows []MetricRow) *Link {
	if len(rows) == 0 {
		return nil
	}
	return rows[0].Link
}

// The last line is still being written: its mark alone is not a text.
func TestParseUnfinished(t *testing.T) {
	for _, end := range []string{"-", "*", "2.", "##", "`", "``"} {
		require.Equal(t, []Block{{Type: "text", Text: "Do this:"}}, parse("Do this:\n\n"+end, testLinks), end)
	}
}

func TestLinks(t *testing.T) {
	for ref, want := range map[string]string{
		"host:web-01": "/hosts/web-01", "host:../x": "", "container:a/b/c": "", "container:a": "", "alerts": "/alerts", "hosts": "/hosts",
		"dashboards": "/dashboards", "alert-history": "/alerts", "settings": "", "": "", "//evil": "", "metrics:up": "/metrics", "trace:0af7651916cd43dd8448eb211c80319c": "/traces/0af7651916cd43dd8448eb211c80319c", "trace:../hosts": "", "logs:": "/logs",
	} {
		got := testLinks.of(ref)
		if want == "" {
			require.Nil(t, got, ref)
			continue
		}
		require.NotNil(t, got, ref)
		require.Equal(t, want, got.Path, ref)
	}
}

func TestWhen(t *testing.T) {
	for text, want := range map[string]string{
		"now": "2026-12-22T12:00:00Z", "-1h": "2026-12-22T11:00:00Z", "now-30m": "2026-12-22T11:30:00Z", "now - 2 d": "2026-12-20T12:00:00Z",
		"2026-12-22 10:00": "2026-12-22T08:00:00Z", "2026-12-22T10:00:00Z": "2026-12-22T10:00:00Z", "2026-12-22": "2026-12-21T22:00:00Z",
		"1797940800": "2026-12-22T12:00:00Z", "1797940800000": "2026-12-22T12:00:00Z", "": "2026-12-22T12:00:00Z",
	} {
		got, err := testLinks.when(text, testLinks.now)
		require.NoError(t, err, text)
		require.Equal(t, want, got.UTC().Format(time.RFC3339), text)
	}
	for _, text := range []string{"yesterday", "-1y", "-999999w", "5"} {
		_, err := testLinks.when(text, testLinks.now)
		require.Error(t, err, text)
	}
}
