package logs

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The UI reads the same examples: tools/steps-check.mjs.
func TestSteps(t *testing.T) {
	raw, err := os.ReadFile("testdata/steps.json")
	require.NoError(t, err)
	var examples struct {
		Good map[string]string // the text and its usual form
		None []string          // nothing is counted
		Bad  map[string]string // the text and the kind of the mistake
	}
	require.NoError(t, json.Unmarshal(raw, &examples))
	for text, want := range examples.Good {
		x, err := Parse(text)
		require.NoError(t, err, text)
		require.NotNil(t, x.Stats, text)
		require.Equal(t, want, x.Stats.String(), text)
		again, err := Parse("| " + want)
		require.NoError(t, err, want)
		require.Equal(t, want, again.Stats.String())
	}
	for _, text := range examples.None {
		x, err := Parse(text)
		require.NoError(t, err, text)
		require.Nil(t, x.Stats, text)
	}
	for text, kind := range examples.Bad {
		_, err := Parse(text)
		var bad *StepError
		require.ErrorAs(t, err, &bad, text)
		require.Equal(t, kind, bad.Kind, text)
	}
}

// shopRows and bankRows are lines of several kinds.
func shopRows() []Row {
	nginx := Source{Container, "web-01", "nginx"}
	return []Row{
		{Source: api, Message: `{"path":"/cart","status":200,"duration_ms":10,"user":{"id":"u1"},"name":"json name"}`},
		{Source: api, Message: `{"path":"\/cart","status":500,"duration_ms":30,"user":{"id":"u2"}}`, Level: "error"},
		{Source: api, Message: `path=/pay status=502 duration_ms=70 user.id=u1 took=1.5s size=2KB`, Level: "error"},
		{Source: api, Message: `path=/pay status=404 duration_ms=90 took=500ms size=1KB`},
		{Source: nginx, Message: `10.0.0.1 - "GET /cart" 503`},
		{Source: nginx, Message: `10.0.0.2 - "GET /pay" 200`},
		{Source: nginx, Message: `worker process 500 exited`},
		{Source: pay, Message: "done", Attrs: []Attr{{"status", "500"}, {"path", "/attr"}, {"image", "x"}}},
		{Source: sys, Message: "plain text, error status:500 here"},
	}
}

func bankRows() []Row {
	return []Row{
		{Source: cart, Message: `path=/pay status=500 duration_ms=1000 took=3s`, Level: "error"},
		{Source: cart, Message: `path=/pay status=200 duration_ms=NaN`},
	}
}

var boardPatterns = []Pattern{{Container, "nginx", `<ip> - "<method> <path>" <status>`}}

// board writes the lines to two stores.
func board(t *testing.T) (parts []Shard, f Filter) {
	t.Helper()
	at := time.Now().Add(-2 * time.Hour).Truncate(time.Hour).UTC()
	shop, bank := open(t, t.TempDir()), open(t, t.TempDir())
	t.Cleanup(func() { require.NoError(t, errors.Join(shop.Close(), bank.Close())) })
	for batch, s := range map[string]*Store{"S": shop, "B": bank} {
		rows := shopRows()
		if s == bank {
			rows = bankRows()
		}
		for i := range rows {
			rows[i].Number, rows[i].Time = i, at.Add(time.Duration(i)*time.Minute)
			rows[i].Level = cmp.Or(rows[i].Level, "info")
		}
		require.NoError(t, s.Write(batch, rows))
		s.Flush()
	}
	return []Shard{{shop, "shop", boardPatterns}, {bank, "bank", nil}}, Filter{From: at.Add(-time.Minute), To: at.Add(time.Hour)}
}

func count(t *testing.T, parts []Shard, f Filter, text string) (string, StatsAnswer) {
	t.Helper()
	x, err := Parse(text)
	require.NoError(t, err, text)
	require.NoError(t, x.Stats.Check(), text)
	f.Expr = x
	step, start, err := x.Stats.Step(f.From, f.To, 0)
	require.NoError(t, err, text)
	out, err := NewEngine().Stats(context.Background(), parts, f, step, start)
	require.NoError(t, err, text)
	var b []string
	for _, r := range out.Rows {
		one := strings.Join(r.By, ",") + "="
		if !r.Time.IsZero() {
			one = r.Time.Format("15:04") + " " + one
		}
		for i, v := range r.Values {
			if i > 0 {
				one += ";"
			}
			one += fmt.Sprint(v)
		}
		b = append(b, one)
	}
	return strings.Join(b, " "), out
}

func TestStats(t *testing.T) {
	parts, f := board(t)
	for text, want := range map[string]string{
		"level:error | count by name":                 "api=2 cart=1",
		"level:error | count by project, name":        "shop,api=2 bank,cart=1",
		"| count":                                     "=11",
		"nothing | count":                             "",
		"nothing | count by name":                     "",
		"status:>=500 | top 10 path":                  "/cart=2 /pay=2 /attr=1",
		"status:>=500 | top 1 path":                   "/cart=2",
		"| count by status | sort by status asc":      "200=3 404=1 500=3 502=1 503=1",
		"name:api | p95(duration_ms) by path":         "/pay=90 /cart=30",
		"| avg(duration_ms) by path | sort asc":       "/cart=20 /pay=386.6666666666667",
		"| sum(duration_ms), max(duration_ms), count": "=1200;1000;11",
		"| uniq(user.id)":                             "=2",
		"| uniq(user.id) by path":                     "/cart=2 /pay=1",
		"| uniq(host)":                                "=2",
		"| count(took)":                               "=3",
		"| max(took) by name":                         "cart=3e+09 api=1.5e+09",
		"took:>1s | count by name":                    "api=1 cart=1",
		"size:>=2KB | count":                          "=1",
		"| max(size)":                                 "=2000",
		"path:=/cart | count":                         "=3",
		"path:/ca* | count":                           "=3",
		"path:*AR* | count":                           "=3",
		"path:* | count":                              "=9",
		"-path:* | count":                             "=2",
		"path:=/cart,/attr status:500,503 | count":    "=3",
		"-status:>=500 | count":                       "=6",
		"status:500 | count by name":                  "api=1 cart=1 journald=1 payments=1",
		"| count by @name":                            "json name=1",
		"| count by method, ip | sort by ip asc":      "GET,10.0.0.1=1 GET,10.0.0.2=1",
		"done | count by message":                     "done=1",
		`message:="done" | count`:                     "=1",
		"project:bank | count":                        "=11", // the service leaves projects out, not the engine
	} {
		if strings.HasPrefix(text, "project:") {
			continue
		}
		got, _ := count(t, parts, f, text)
		assert.Equal(t, want, got, text)
	}
	_, out := count(t, parts, f, "| avg(took), max(size), max(duration_ms)")
	require.Equal(t, []string{Nanos, Bytes, NoUnit}, out.Units)
	_, out = count(t, parts, f, "| top 1 path")
	require.True(t, out.More)
}

func TestStatsOverTime(t *testing.T) {
	parts, f := board(t)
	at := f.From.Add(time.Minute)
	clock := func(minutes int) string { return at.Add(time.Duration(minutes) * time.Minute).Format("15:04") }
	got, _ := count(t, parts, f, "level:error | count by name every 2m")
	require.Equal(t, strings.Join([]string{clock(0) + " api=1", clock(2) + " api=1", clock(0) + " cart=1"}, " "), got)
	got, _ = count(t, parts, f, "level:error | count every 1h")
	require.Equal(t, clock(0)+" =3", got)
	got, out := count(t, parts, f, "| max(duration_ms) by path every 1h | limit 1")
	require.Equal(t, clock(0)+" /pay=1000", got)
	require.True(t, out.More)

	// The same answer when all groups cannot be followed at once.
	x, err := Parse("| max(duration_ms) by path, project every 1h | limit 1")
	require.NoError(t, err)
	f.Expr = x
	out, err = NewEngine().countTop(context.Background(), 2, parts, f, *x.Stats, time.Hour, at, 1)
	require.NoError(t, err)
	require.Len(t, out.Rows, 1)
	require.Equal(t, []string{"/pay", "bank"}, out.Rows[0].By)
	require.True(t, out.More)

	for text, want := range map[string]time.Duration{"| count every auto": time.Minute, "| count": 0, "| count every 1d": 24 * time.Hour} {
		x, err := Parse(text)
		require.NoError(t, err)
		step, _, err := x.Stats.Step(f.From, f.To, 0)
		require.NoError(t, err)
		require.Equal(t, want, step, text)
	}
	x, err = Parse("| count every 1s")
	require.NoError(t, err)
	_, _, err = x.Stats.Step(f.From, f.To, 0)
	require.Error(t, err)
	x, _ = Parse("| count every 1d")
	_, start, _ := x.Stats.Step(time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), 2*time.Hour)
	require.Equal(t, time.Date(2026, 12, 19, 22, 0, 0, 0, time.UTC), start, "a day begins at midnight of the reader")
}

func TestSearchByFields(t *testing.T) {
	parts, f := board(t)
	for text, want := range map[string]int{"status:>=500": 4, "path:=/cart": 3, "-status:>=500 -path:*": 2, "status:500": 3, "ip:10.0.0.1": 1} {
		x, err := Parse(text)
		require.NoError(t, err)
		f.Expr, f.Patterns = x, parts[0].Patterns
		lines, _, err := NewEngine().Search(context.Background(), parts[0].Store, f, 100)
		require.NoError(t, err)
		require.Len(t, lines, want, text)
		for _, l := range lines {
			for _, a := range l.Attrs {
				require.NotContains(t, a.Name, internal)
			}
		}
		groups, err := NewEngine().Groups(context.Background(), parts[0].Store, f, "")
		require.NoError(t, err)
		n := int64(0)
		for _, g := range groups {
			n += g.Count
		}
		require.EqualValues(t, want, n, text)
	}
}

func TestFields(t *testing.T) {
	parts, f := board(t)
	f.Patterns = parts[0].Patterns
	list, err := NewEngine().Fields(context.Background(), parts[0].Store, f)
	require.NoError(t, err)
	found := map[string]FieldInfo{}
	for _, one := range list {
		found[one.Name] = one
	}
	require.Equal(t, "path", list[0].Name)
	require.True(t, found["status"].Number)
	require.True(t, found["took"].Number)
	require.False(t, found["user.id"].Number)
	require.Equal(t, FieldInfo{"ip", FromPattern, false, "10.0.0.2", 2}, FieldInfo{found["ip"].Name, found["ip"].From, false, "10.0.0.2", found["ip"].Lines})
	require.Equal(t, "json name", found["@name"].Example)
	require.Equal(t, FromAttr, found["image"].From)
	require.NotContains(t, found, "level")
}

func TestPatterns(t *testing.T) {
	for text, want := range map[string]error{
		`<ip> - "<method> <path>" <status>`: nil, `<34> <text>`: nil, `a <_> b <c>`: nil,
		"": ErrPatternFields, "no parts": ErrPatternFields, "<_>": ErrPatternFields, "<a><b>": ErrPatternNear, "<a> <a>": ErrPatternName, "<level> x": ErrPatternName, "<a>\n<b>": ErrPatternLong,
	} {
		require.Equal(t, want, Pattern{Container, "x", text}.Check(), text)
	}
}

// FuzzCounts checks that any text gives either a mistake or a query that the engine understands.
func FuzzCounts(f *testing.F) {
	for _, s := range []string{
		`level:error | count by name`, `status:>=500 | top 10 path`, `service:api | p95(duration_ms) by path every 5m`, `a "b c"* -/re/ x:="1,2",3 y:*z @name:q | count, sum("a b") by "c|d" | sort by count asc | limit 3`,
		`user.id:>5ms -k:v* | uniq(message) by project, level every auto`, "`\"'\\|<>{}()[]!~*:=", `x:"unclosed | count`, `"\` + "\x00\xff" + `" | min(ё) every 7d`,
	} {
		f.Add(s, `<a> [<b>] "<c>`)
	}
	f.Fuzz(func(t *testing.T, text, pattern string) {
		x, err := Parse(text)
		if err != nil {
			return
		}
		text = strings.ToValidUTF8(text, "?") // as JSON gives it
		filter := Filter{Expr: x, Types: []string{text}, Project: text}
		p := Pattern{Container, text, strings.ToValidUTF8(pattern, "?")}
		if p.Check() == nil {
			filter.Patterns = []Pattern{p}
		}
		query := filter.logsQL("")
		if s := x.Stats; s != nil && s.Check() == nil {
			where, pipes, r := filter.build("", s.need)
			own := where + pipes
			query = own + " | " + s.logsQL(r, time.Minute, time.Unix(7, 0), 10)
			if again, err := Parse("| " + s.String()); err != nil || again.Stats.String() != s.String() {
				t.Fatalf("%q is written as %q: %v", text, s.String(), err)
			}
		}
		q, err := logstorage.ParseQuery(query)
		if err != nil {
			t.Fatalf("%q gives %s: %v", text, query, err)
		}
		if _, err := logstorage.ParseQuery(q.String()); err != nil {
			t.Fatalf("%q gives %s: %v", text, q.String(), err)
		}
	})
}

func TestNumbers(t *testing.T) {
	for text, want := range map[string]float64{"5": 5, "-1.5": -1.5, "10ms": 1e7, "1h30m": 5.4e12, "2KB": 2000, "1MiB": 1 << 20, "3B": 3} {
		n, ok := number(text)
		require.True(t, ok, text)
		require.InDelta(t, want, n, 0, text)
	}
	for _, text := range []string{"", "abc", "0x1F", "1e5", "NaN", "inf", "5 5"} {
		n, ok := number(text)
		require.False(t, ok && !math.IsNaN(n), text)
	}
}
