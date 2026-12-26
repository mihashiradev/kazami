package alerting

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var start = time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)

func TestMatchers(t *testing.T) {
	labels := map[string]string{"host": "db-01", "severity": "critical"}
	for text, want := range map[string]bool{"host = db-01": true, "host != db-01": false, "host =~ db-.*": true, "host =~ db": false, "host !~ web.*": true, "team = ": true, "team != ": false} {
		p := strings.SplitN(text, " ", 3)
		ms, err := Matchers{{" " + p[0], p[1], p[2]}}.Check()
		require.NoError(t, err)
		require.Equal(t, want, ms.Match(labels), text)
	}
	require.True(t, Matchers{}.Match(labels))
	for _, bad := range []Matcher{{"", "=", "x"}, {"a b", "=", "x"}, {"a", "~", "x"}, {"a", "=~", "("}} {
		_, err := Matchers{bad}.Check()
		require.ErrorIs(t, err, ErrMatcher, bad)
	}
}

func TestAdvance(t *testing.T) {
	require.Equal(t, "(a or b) > 90.5", Condition("a or b", ">", 90.5))
	require.Equal(t, "up", Condition("up", "", 5))
	series := []Sample{{Labels: map[string]string{"host": "a"}, Value: 95}}
	id := InstanceID("r", series[0].Labels)
	at := func(sec int) time.Time { return start.Add(time.Duration(sec) * time.Second) }

	step := Advance("r", nil, series, nil, time.Minute, at(0))
	require.Equal(t, Pending, step.Now[id].State)
	require.Empty(t, step.Fired)
	require.Empty(t, Advance("r", step.Now, nil, nil, time.Minute, at(30)).Now, "a pending alert goes without a trace")

	step = Advance("r", step.Now, series, nil, time.Minute, at(60))
	require.Len(t, step.Fired, 1)
	require.Equal(t, at(0), step.Now[id].Since)
	require.Equal(t, at(60), step.Now[id].FiredAt)
	step = Advance("r", step.Now, series, nil, time.Minute, at(90))
	require.Empty(t, step.Fired, "it fires once")

	require.Equal(t, []string{id}, Lost("r", step.Now, nil))
	firing := step
	require.Len(t, Advance("r", firing.Now, nil, nil, time.Minute, at(120)).Resolved, 1, "there is data, and it is fine")
	for range Patience {
		step = Advance("r", step.Now, nil, map[string]bool{id: true}, time.Minute, at(120))
		require.Empty(t, step.Resolved, "no data does not mean that it is fine")
	}
	require.Len(t, Advance("r", step.Now, nil, map[string]bool{id: true}, time.Minute, at(180)).Resolved, 1)

	step = Advance("r", nil, series, nil, 0, at(0))
	require.Len(t, step.Fired, 1, "no time to hold")
}

func alert(id string, labels ...string) Alert {
	a := Alert{ID: id, Rule: "r1", Name: "Disk", Labels: map[string]string{LabelName: "Disk", LabelSeverity: Critical}, FiredAt: start}
	for i := 0; i < len(labels); i += 2 {
		a.Labels[labels[i]] = labels[i+1]
	}
	a.Severity = a.Labels[LabelSeverity]
	return a
}

// world runs plans and keeps what was sent as "kind target ids".
type world struct {
	t        *testing.T
	st       *State
	now      time.Time
	routes   []Route
	targets  map[string]Target
	silenced string // host
}

func (w *world) run(after time.Duration, alerts ...Alert) []string {
	w.t.Helper()
	w.now = w.now.Add(after)
	raw, err := json.Marshal(w.st) // the hub may be restarted at any moment
	require.NoError(w.t, err)
	w.st = NewState()
	require.NoError(w.t, json.Unmarshal(raw, w.st))
	out := []string{}
	for _, s := range w.st.Plan(w.now, alerts, w.routes, w.targets, func(l map[string]string) bool { return w.silenced != "" && l["host"] == w.silenced }) {
		ids := []string{}
		for _, a := range s.Alerts {
			ids = append(ids, a.ID)
		}
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %s %s", s.Kind, s.Target, strings.Join(ids, ","), s.Reason)))
	}
	return out
}

func newWorld(t *testing.T) *world {
	return &world{t: t, st: NewState(), now: start, targets: map[string]Target{"tg": {}, "slack": {}, "pd": {}}, routes: []Route{
		{ID: "crit", Matchers: Matchers{{LabelSeverity, "=", Critical}}, Targets: []string{"pd", "slack"}, Continue: true, GroupBy: []string{LabelName}, Wait: 10 * time.Second, Repeat: time.Hour},
		{ID: "prod", Matchers: Matchers{{LabelProject, "=", "prod"}}, Targets: []string{"tg"}, GroupBy: []string{"host"}},
		{ID: "default", Targets: []string{"slack"}, GroupBy: []string{LabelName}, Repeat: 4 * time.Hour},
	}}
}

func TestPick(t *testing.T) {
	w := newWorld(t)
	pick := func(labels ...string) (out []string) {
		for _, r := range Pick(append(slices.Clone(w.routes), Route{ID: "me", Personal: true}), alert("a", labels...).Labels) {
			out = append(out, r.ID)
		}
		return out
	}
	require.Equal(t, []string{"crit", "prod", "me"}, pick(LabelProject, "prod"))
	require.Equal(t, []string{"crit", "default", "me"}, pick())
	require.Equal(t, []string{"default", "me"}, pick(LabelSeverity, Info))
}

func TestPlan(t *testing.T) {
	w := newWorld(t)
	a, b := alert("a", "host", "db"), alert("b", "host", "web")
	require.Empty(t, w.run(0, a), "the group waits")
	require.Equal(t, []string{"fired pd a,b", "fired slack a,b"}, w.run(10*time.Second, a, b), "two routes lead to slack, it gets one message")
	require.Empty(t, w.run(10*time.Second, a, b))

	c := alert("c", "host", "api")
	require.Empty(t, w.run(10*time.Second, a, b, c), "news not more often than once a minute")
	require.Empty(t, w.run(10*time.Second, a, c))
	require.Equal(t, []string{"fired pd c", "fired slack c", "resolved pd b", "resolved slack b"}, w.run(30*time.Second, a, c))

	require.Empty(t, w.run(59*time.Minute, a, c))
	a.Acked = true
	require.Equal(t, []string{"repeated pd c", "repeated slack c"}, w.run(time.Minute, a, c), "somebody works on a")
	require.Equal(t, []string{"resolved pd a,c", "resolved slack a,c"}, w.run(2*time.Minute))
	require.Empty(t, w.st.Groups)
	require.Empty(t, w.st.Told)

	require.Empty(t, w.run(0, a))
	require.Empty(t, w.run(5*time.Second), "it was over before anybody was told")
	require.Empty(t, w.st.Groups)
}

func TestPlanSilenceAndSwitches(t *testing.T) {
	w := newWorld(t)
	w.routes = []Route{{ID: "default", Targets: []string{"slack", "tg"}, GroupBy: []string{LabelName}}}
	w.targets["tg"] = Target{Off: true}
	w.silenced = "db"
	a := alert("a", "host", "db")
	require.Equal(t, []string{"fired slack a silenced", "fired tg a silenced"}, w.run(0, a))
	require.Empty(t, w.run(time.Minute, a), "one record is enough")
	w.silenced = ""
	require.Equal(t, []string{"fired slack a", "fired tg a skipped"}, w.run(time.Minute, a))
}

func TestPlanAfterSilence(t *testing.T) {
	w := newWorld(t)
	w.routes = []Route{{ID: "default", Targets: []string{"slack"}, GroupBy: []string{LabelName}}}
	a := alert("a", "host", "db")
	w.silenced = "db"
	require.Equal(t, []string{"fired slack a silenced"}, w.run(0, a))
	w.silenced = ""
	require.Equal(t, []string{"fired slack a"}, w.run(time.Minute, a), "it is still on when the silence ends")
	w.silenced = "db"
	require.Equal(t, []string{"resolved slack a silenced"}, w.run(time.Minute))
	require.Empty(t, w.st.Told)

	w.targets["slack"] = Target{SkipResolved: true}
	w.silenced = ""
	require.Equal(t, []string{"fired slack a"}, w.run(time.Minute, a))
	require.Equal(t, []string{"resolved slack a skipped"}, w.run(time.Minute))

	w.targets["slack"] = Target{Off: true}
	require.Equal(t, []string{"fired slack a skipped"}, w.run(time.Minute, a))
	w.targets["slack"] = Target{}
	require.Equal(t, []string{"fired slack a"}, w.run(time.Minute, a), "the channel was turned on")
	delete(w.targets, "slack")
	require.Empty(t, w.run(time.Minute), "the channel was deleted")
	require.Empty(t, w.st.Told)
}

func TestPlanForPeople(t *testing.T) {
	w := newWorld(t)
	quiet := true
	w.targets["user"] = Target{Wait: func(a Alert) bool { return quiet && a.Severity != Critical }}
	w.targets["slack"] = Target{Not: func(a Alert) bool { return a.Labels["host"] == "db" }}
	w.routes = []Route{
		{ID: "default", Targets: []string{"slack"}, GroupBy: []string{LabelName}},
		{ID: "user:1", Targets: []string{"user"}, GroupBy: []string{LabelName}, Personal: true},
	}
	a, b := alert("a", "host", "db"), alert("b", "host", "db", LabelSeverity, Warning)
	require.Equal(t, []string{"fired user a"}, w.run(0, a, b), "only the critical one passes at night")
	quiet = false
	require.Equal(t, []string{"fired user b"}, w.run(time.Hour, a, b))

	w.st.Forget(func(a Alert) bool { return a.Rule == "r1" })
	require.Empty(t, w.run(time.Hour), "a deleted rule sends nothing")
}

func TestText(t *testing.T) {
	require.Equal(t, "db /: 93.4%, {{nope}} x", Render("{{host}} {{ mount }}: {{value}}, {{nope}} {{ .Labels.a }}", map[string]string{"host": "db", "mount": "/", "a": "x"}, "93.4%"))
	for _, c := range []struct {
		v                float64
		unit, lang, want string
	}{
		{93.44, "percent", "ru", "93,4 %"}, {93.44, "percent", "en", "93.4%"}, {0, "none", "uk", "0"}, {0.128, "none", "en", "0.13"}, {1234.5, "none", "en", "1234"},
		{1536, "bytes", "en", "1.5 KB"}, {3 << 30, "bytes", "ru", "3 ГБ"}, {2048, "bytes_rate", "uk", "2 КБ/с"}, {81, "celsius", "ru", "81 °C"}, {1.5, "seconds", "en", "1.5 s"}, {12.25, "per_sec", "de", "12,2/s"}, {93.44, "percent", "pl", "93,4%"}, {1536, "bytes_rate", "fr", "1,5 Ko/s"},
	} {
		require.Equal(t, c.want, FormatValue(c.v, c.unit, c.lang))
	}
}
