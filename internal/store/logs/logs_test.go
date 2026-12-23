package logs

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	flag.Parse() // before the settings of the engine, which are flags too
	if err := Setup(slog.New(slog.DiscardHandler), 0); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir, Options{Now: time.Now, Retention: 7 * 24 * time.Hour})
	require.NoError(t, err)
	return s
}

var (
	api  = Source{Container, "web-01", "api"}
	cart = Source{Container, "web-02", "cart"}
	sys  = Source{System, "web-01", Journal}
	pay  = Source{Program, "", "payments"}
)

func texts(lines []Line) []string {
	out := []string{}
	for _, l := range lines {
		out = append(out, l.Message)
	}
	return out
}

func TestSearch(t *testing.T) {
	s, e, ctx := open(t, t.TempDir()), NewEngine(), context.Background()
	defer func() { require.NoError(t, s.Close()) }()
	at := time.Now().Add(-time.Hour).Truncate(time.Second).UTC()
	rows := []Row{
		{Source: api, Level: "error", Message: "Connection reset by db-01"},
		{Source: api, Level: "info", Message: "GET /api/cart?id=7 status=200", Attrs: []Attr{{"image", "shop/api:2"}, {"empty", ""}}},
		{Source: cart, Level: "warn", Message: "connection timeout after 5s"},
		{Source: sys, Level: "info", Message: "Started docker.service"},
		{Source: pay, Level: "error", Message: "Платёж отклонён банком", TraceID: "4bf92f3577b34da6"},
		{Source: pay, Level: "debug", Message: "PaymentError: \"quoted\" {json} | stats count()"},
	}
	for i := range rows {
		rows[i].Number, rows[i].Time = i, at.Add(time.Duration(i)*time.Second)
	}
	require.NoError(t, s.Write("B1", rows))
	s.Flush()

	find := func(query string, change ...func(*Filter)) []string {
		t.Helper()
		x, err := Parse(query)
		require.NoError(t, err)
		f := Filter{Expr: x, From: at.Add(-time.Minute), To: at.Add(time.Minute)}
		for _, fn := range change {
			fn(&f)
		}
		lines, next, err := e.Search(ctx, s, f, 100)
		require.NoError(t, err)
		require.Zero(t, next)
		return texts(lines)
	}
	message := func(list ...int) []string {
		out := []string{}
		for _, i := range list {
			out = append(out, rows[i].Message)
		}
		return out
	}
	for query, want := range map[string][]int{
		"":                                    {5, 4, 3, 2, 1, 0},
		"connection":                          {2, 0},
		"CONNECTION":                          {2, 0},
		"connection -reset":                   {2},
		"-connection":                         {5, 4, 3, 1},
		`"connection reset"`:                  {0},
		"conn*":                               {2, 0},
		"*nnect":                              {2, 0},
		"nnect":                               {},
		"/api/cart":                           {1},
		`/time.ut \w+ \d/`:                    {2},
		`-/time.ut/ connection`:               {0},
		"отклонен":                            {4},
		"платеж":                              {4},
		"*КЛОНЕН":                             {4},
		"PaymentError":                        {5},
		"paymenterror":                        {},
		"level:error":                         {4, 0},
		"-level:error,info":                   {5, 2},
		"host:web-01":                         {3, 1, 0},
		`host:"web-02",web-01 db`:             {0}, // db-01 is two words
		"container:cart":                      {2},
		"-trace_id:4bf92f3577b34da6 payment*": {5},
		"trace_id:db-01":                      {0}, // it is in the text
		"trace_id:4bf92f3577b34da6":           {4},
		"status=200":                          {1},
		`"| stats count()"`:                   {5},
		`"{json} |"`:                          {5},
		"nothing":                             {},
	} {
		require.Equal(t, message(want...), find(query), query)
	}
	require.Equal(t, message(4, 0), find("", func(f *Filter) { f.Levels = []string{"error"} }))
	require.Equal(t, message(3, 1, 0), find("", func(f *Filter) { f.Hosts = []string{"web-01"} }))
	require.Equal(t, message(1), find("", func(f *Filter) { f.From, f.To = rows[1].Time, rows[1].Time }), "both ends are included")

	lines, _, err := e.Search(ctx, s, Filter{Names: []string{"api"}, From: at, To: at.Add(time.Minute)}, 1)
	require.NoError(t, err)
	want := rows[1]
	want.Attrs = want.Attrs[:1]
	require.Equal(t, []Line{{Row: want, Batch: "B1"}}, lines)
	lines, _, err = e.Search(ctx, s, Filter{Names: []string{"payments"}, Levels: []string{"error"}, From: at, To: at.Add(time.Minute)}, 1)
	require.NoError(t, err)
	require.Equal(t, "4bf92f3577b34da6", lines[0].TraceID)

	f := Filter{Hosts: []string{"web-01"}, Levels: []string{"info"}, From: at, To: at.Add(time.Minute)}
	require.True(t, f.Chosen(Level))
	require.False(t, f.Chosen(Name))
	count := func(skip string) map[string]int64 {
		t.Helper()
		out := map[string]int64{}
		list, err := e.Groups(ctx, s, f, skip)
		require.NoError(t, err)
		for _, g := range list {
			out[g.Name+" "+g.Level] = g.Count
		}
		return out
	}
	require.Equal(t, map[string]int64{"api info": 1, "journald info": 1}, count(""))
	require.Equal(t, map[string]int64{"api info": 1, "journald info": 1, "api error": 1}, count(Level), "the choice of the facet itself does not count")

	hist, err := e.Histogram(ctx, s, Filter{From: at.Add(time.Second), To: at.Add(time.Minute)}, 3*time.Second)
	require.NoError(t, err)
	got := map[string]int64{}
	for _, b := range hist {
		got[fmt.Sprint(b.Start.Sub(at).Seconds(), " ", b.Level)] = b.Count
	}
	require.Equal(t, map[string]int64{"1 info": 2, "1 warn": 1, "4 error": 1, "4 debug": 1}, got)
}

func TestPages(t *testing.T) {
	s, e, ctx := open(t, t.TempDir()), NewEngine(), context.Background()
	defer func() { require.NoError(t, s.Close()) }()
	at := time.Now().Add(-time.Hour).Truncate(time.Second).UTC()
	var rows []Row
	for i := range 500 { // every ten lines have the same time, and 200 of them too
		when := at.Add(time.Duration(i/10) * time.Second)
		if i >= 100 && i < 300 {
			when = at.Add(10 * time.Second)
		}
		rows = append(rows, Row{Source: api, Number: i, Time: when, Level: "info", Message: fmt.Sprint("line ", i)})
	}
	require.NoError(t, s.Write("B", rows))
	s.Flush()
	seen, f := map[string]bool{}, Filter{From: at, To: at.Add(time.Hour)}
	for pages := 0; ; pages++ {
		require.Less(t, pages, 60)
		lines, next, err := e.Search(ctx, s, f, 25)
		require.NoError(t, err)
		for _, l := range lines {
			require.False(t, seen[l.Message], l.Message)
			seen[l.Message] = true
		}
		if next.IsZero() {
			break
		}
		f.To = next
	}
	require.Len(t, seen, len(rows))

	around, err := e.Around(ctx, s, api, rows[200].Time, "B", 200, 3)
	require.NoError(t, err)
	require.Equal(t, []string{"line 197", "line 198", "line 199", "line 200", "line 201", "line 202", "line 203"}, texts(around))
	around, err = e.Around(ctx, s, api, rows[0].Time, "B", 0, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"line 0", "line 1", "line 2"}, texts(around))

	have, err := e.Written(ctx, s, "B", at, at.Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, have, 500)
	have, err = e.Written(ctx, s, "C", at, at.Add(time.Hour))
	require.NoError(t, err)
	require.Empty(t, have)

	short, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer cancel()
	_, _, err = e.Search(short, s, f, 25)
	require.ErrorIs(t, err, ErrTimeout)
}

func TestStoreKeepsLines(t *testing.T) {
	dir, e, ctx := t.TempDir(), NewEngine(), context.Background()
	now := time.Now().UTC()
	s := open(t, dir)
	require.True(t, s.Fits(now, now))
	require.False(t, s.Fits(now.Add(-8*24*time.Hour), now))
	require.False(t, s.Fits(now.Add(time.Hour), now))
	require.NoError(t, s.Write("B", []Row{
		{Source: api, Number: 0, Time: now, Level: "info", Message: "new"},
		{Source: api, Number: 1, Time: now.Add(-3 * 24 * time.Hour), Level: "info", Message: "old"},
	}))
	require.NoError(t, s.Close())
	days, err := Days(dir)
	require.NoError(t, err)
	require.Len(t, days, 2)

	s, err = Open(dir, Options{Now: time.Now, Retention: 24 * time.Hour})
	require.NoError(t, err)
	lines, _, err := e.Search(ctx, s, Filter{From: now.Add(-100 * time.Hour), To: now.Add(time.Hour)}, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"new"}, texts(lines), "a shorter term deletes old days")
	require.NoError(t, s.Close())
}

func TestStoreThatCrashesTheHub(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, guardFile)
	require.NoError(t, os.WriteFile(path, []byte("2"), 0o600))
	s := open(t, dir)
	require.NoError(t, s.Close())
	require.NoFileExists(t, path)

	require.NoError(t, os.WriteFile(path, []byte("3"), 0o600))
	o := Options{Now: time.Now, Retention: 24 * time.Hour}
	_, err := Open(dir, o)
	require.ErrorIs(t, err, ErrCrashes)
	o.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	s, err = Open(dir, o)
	require.NoError(t, err)
	require.NoError(t, s.Close())
}

func TestSpellings(t *testing.T) {
	require.Equal(t, []string{"timeout", "Timeout", "TIMEOUT"}, spellings("timeout"))
	require.Equal(t, []string{"TimeOut", "timeout", "Timeout", "TIMEOUT"}, spellings("TimeOut"))
	require.ElementsMatch(t, []string{"счет", "счёт", "Счет", "Счёт", "СЧЕТ", "СЧЁТ"}, spellings("счёт"))
	require.LessOrEqual(t, len(spellings("перенесённее-перенесённее")), 8)
	require.LessOrEqual(t, len(spellings("Перережете")), maxSpellings)
}

func TestParse(t *testing.T) {
	x, err := Parse(`-"a \"b\" c" host:db-01,"x y" -level:debug http://a.b:80 - * "open`)
	require.NoError(t, err)
	require.Equal(t, []Values{{Host, []string{"db-01", "x y"}, false}, {Level, []string{"debug"}, true}}, x.Fields)
	require.Len(t, x.Terms, 4)
	require.Equal(t, `a "b" c`, x.Terms[0].Any[0])
	require.True(t, x.Terms[0].Not)
	require.Equal(t, "http://a.b:80", x.Terms[1].Any[0])
	require.Equal(t, "open", x.Terms[3].Any[0])

	var bad *RegexpError
	_, err = Parse(`x /a(b/`)
	require.ErrorAs(t, err, &bad)
	require.Equal(t, "a(b", bad.Text)
	_, err = Parse(strings.Repeat("a ", 60))
	require.ErrorIs(t, err, ErrTerms)
}

var literal = regexp.MustCompile(`"(?:\\.|[^"\\])*"`)

// Whatever people type, the engine must get a correct query that only filters.
func FuzzParse(f *testing.F) {
	for _, q := range []string{`a "b c" -d *e f* host:x,y /re/`, "\") | delete \\", `"`, "-", "ё*", "\xff", `host:"`, "/(/ x", "| stats count()", "\x00`'\"\\"} {
		f.Add(q)
	}
	f.Fuzz(func(t *testing.T, text string) {
		x, err := Parse(text)
		if err != nil {
			return
		}
		query := Filter{Expr: x}.logsQL("")
		_, err = logstorage.ParseQuery(query)
		require.NoError(t, err, query)
		for _, step := range strings.Split(literal.ReplaceAllString(query, ""), "|")[1:] {
			require.Regexp(t, `^ (unpack_json|unpack_logfmt|coalesce|math|filter)[ (]`, step, query) // they only read fields
		}
	})
}
