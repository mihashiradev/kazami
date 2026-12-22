package logwatch

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/logs"
)

func TestPatterns(t *testing.T) {
	for _, c := range []struct {
		pattern  string
		yes, not []string
	}{
		{"database connection failed", []string{"Database connection FAILED: timeout", "x database  connection\tfailed"}, []string{"database failed", "connection failed"}},
		{"connection reset", []string{"read: connection reset by peer", "(Connection resets)"}, []string{"connection was reset"}},
		{"Exception", []string{"java.lang.NullPointerException: x"}, []string{"except"}},
		{"5**", []string{"GET / 500", "status=502 in 3ms", "code: 503.", `"GET /" 504,`, "HTTP/1.1 [599]"}, []string{"5432", "1500", "took 512ms", "10:00:01.512 ok", "1,500 rows", "5ab", "50", "id 0x500", "a_500"}},
		{"5xx", []string{"status 503"}, []string{"5xx", "404"}},
		{"status 4*4", []string{"Status 404", "status 414!"}, []string{"status 4a4", "status 4044"}},
		{"*00", []string{"code 500", "400"}, []string{"1500", "x00"}},
		{"user * not found", []string{"User bob@x.io not found"}, []string{"user not found", "user a b not found"}},
		{"e*it", []string{"exit code", "edit"}, []string{"e it", "eit"}},
		{"* oom *", []string{"oom"}, []string{"om"}},
		{"ошибка базы", []string{"Ошибка базы данных"}, []string{"ошибка"}},
		{"a/b", []string{"x a/b"}, []string{"ab"}},
		{"line one", []string{"line\none"}, nil},
	} {
		p := Compile(c.pattern)
		require.NotNil(t, p, c.pattern)
		re := regexp.MustCompile("(?i)" + p.expr())
		for _, s := range c.yes {
			require.True(t, p.In(strings.ToLower(s)), "%s in %q", c.pattern, s)
			require.True(t, re.MatchString(s), "%s (%s) in %q", c.pattern, re, s)
		}
		for _, s := range c.not {
			require.False(t, p.In(strings.ToLower(s)), "%s in %q", c.pattern, s)
			require.False(t, re.MatchString(s), "%s (%s) in %q", c.pattern, re, s)
		}
	}
	for _, empty := range []string{"", " ", "*", "* **"} {
		require.Nil(t, Compile(empty), "%q", empty)
	}
}

// The preview and links look for the same lines in the store as the rule does in memory.
func FuzzPattern(f *testing.F) {
	for _, s := range [][2]string{{"5**", "a 500, b"}, {"a * b", "a x  b"}, {"*0*", "x 101."}, {"e*t 5", "exit 5.5 exit 5"}, {"/ё*", "/ёж"}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, text string) {
		p := Compile(strings.ToValidUTF8(pattern, ""))
		if p == nil {
			return
		}
		low := strings.ToLower(strings.ToValidUTF8(text, ""))
		require.Equal(t, regexp.MustCompile(p.expr()).MatchString(low), p.In(low), "%q in %q", pattern, low)
	})
}

func TestSearchIsRead(t *testing.T) {
	x, err := logs.Parse(Cond{Words: []string{"5**", "a/b c"}, Without: []string{"health check"}}.Search())
	require.NoError(t, err)
	require.Len(t, x.Terms, 2)
	require.Equal(t, logs.Regexp, x.Terms[0].Kind)
	require.False(t, x.Terms[0].Not)
	require.Equal(t, logs.Term{Kind: logs.Regexp, Any: []string{`(?i)health\s+check`}, Not: true}, x.Terms[1])
}

func row(host, name, level, text string) logs.Row {
	return logs.Row{Time: time.Unix(int64(len(text)), 0), Source: logs.Source{Type: logs.Container, Host: host, Name: name}, Level: level, Message: text, Number: 7}
}

func TestWatcher(t *testing.T) {
	w, now := New(), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rule := Rule{ID: "r", Project: "shop", Cond: Cond{Words: []string{"reset"}, Without: []string{"expected"}, Level: []string{"error"}, WindowMs: 60_000}}
	see := func(project string, rows ...logs.Row) { w.See("o", project, "b", rows, now) }
	count := func() map[string]int {
		out := map[string]int{}
		list, _ := w.Hits("o", "r", now)
		for _, h := range list {
			out[h.Labels["host"]+"/"+h.Labels["container"]] = h.Count
		}
		return out
	}
	see("shop", row("a", "x", "error", "reset")) // nobody waits for it yet
	w.Set("o", []Rule{rule})
	see("shop", row("a", "x", "error", "Reset"), row("a", "x", "info", "reset"), row("a", "x", "error", "expected reset"), row("b", "y", "error", "reset"))
	see("other", row("a", "x", "error", "reset"))
	w.See("p", "shop", "b", []logs.Row{row("a", "x", "error", "reset")}, now)
	require.Equal(t, map[string]int{"a/x": 1, "b/y": 1}, count())

	now = now.Add(40 * time.Second)
	see("shop", row("a", "x", "error", "reset 2"))
	require.Equal(t, map[string]int{"a/x": 2, "b/y": 1}, count())
	list, _ := w.Hits("o", "r", now)
	require.Equal(t, "reset 2", list[len(list)-1].Line.Text)
	require.Equal(t, "b-7", list[0].Line.ID)
	require.Equal(t, "shop", list[0].Labels["project"])

	now = now.Add(25 * time.Second)
	require.Equal(t, map[string]int{"a/x": 1}, count())

	rule.Cond.WindowMs = 120_000
	w.Set("o", []Rule{rule})
	require.Equal(t, map[string]int{"a/x": 1}, count(), "the window may change")
	rule.Cond.Words = []string{"refused"}
	w.Set("o", []Rule{rule})
	require.Empty(t, count(), "other words start from zero")
	w.Set("o", nil)
	require.Empty(t, count())
}

func TestTooManySources(t *testing.T) {
	w, now := New(), time.Unix(1000, 0)
	w.Set("o", []Rule{{ID: "r", Cond: Cond{Words: []string{"x"}, WindowMs: 60_000}}})
	for i := range maxSources + 5 {
		w.See("o", "", "b", []logs.Row{row(strings.Repeat("h", i+1), "x", "error", "x")}, now)
	}
	list, full := w.Hits("o", "r", now)
	require.Len(t, list, maxSources)
	require.True(t, full)
}

func BenchmarkSee(b *testing.B) {
	w := New()
	var rules []Rule
	for _, words := range [][]string{{"database connection failed", "connection reset", "5**"}, {"out of memory", "panic", "fatal"}, {"timeout", "refused"}} {
		rules = append(rules, Rule{ID: words[0], Cond: Cond{Words: words, WindowMs: 60_000}})
	}
	w.Set("o", rules)
	rows := []logs.Row{row("web", "api", "info", `2026-01-01T10:00:01.512Z INFO GET /api/v1/orders?page=15 200 in 35ms ip=10.0.5.15 agent="Mozilla/5.0 (X11; Linux x86_64)" trace=5f1c0b7a`)}
	now := time.Unix(1000, 0)
	b.SetBytes(int64(len(rows[0].Message)))
	for b.Loop() {
		w.See("o", "", "b", rows, now)
	}
}
