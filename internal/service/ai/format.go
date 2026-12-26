package ai

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Link is a page of the UI.
type Link struct {
	Path  string            `json:"path"`
	Query map[string]string `json:"query,omitempty"`
}

// Block is a part of an answer.
type Block struct {
	Type    string      `json:"type" enum:"charts,metrics,heading,bullets,verdict,text,code,next"`
	Title   string      `json:"title,omitempty"`
	Text    string      `json:"text,omitempty" description:"The only markup is **bold** and code in backquotes"`
	Ordered bool        `json:"ordered,omitempty" description:"The points are numbered"`
	Points  []string    `json:"points,omitempty"`
	Metrics []MetricRow `json:"metrics,omitempty"`
	Areas   []AreaRow   `json:"areas,omitempty"`
	Charts  []Chart     `json:"charts,omitempty"`
	Next    []NextStep  `json:"next,omitempty"`
}

// MetricRow is a line of a table of values.
type MetricRow struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Change string `json:"change"`
	Tone   string `json:"tone" enum:"good,bad,neutral"`
	Link   *Link  `json:"link"`
}

// AreaRow is a line of a verdict.
type AreaRow struct {
	Area   string `json:"area"`
	Status string `json:"status" enum:"ok,warn,crit"`
	Rating string `json:"rating"`
	Reason string `json:"reason"`
}

// NextStep is a question to ask or a page to open.
type NextStep struct {
	Label    string `json:"label"`
	Question string `json:"question,omitempty"`
	Link     *Link  `json:"link,omitempty"`
}

// Chart is a graph with its data.
type Chart struct {
	Title          string      `json:"title"`
	Query          string      `json:"query"`
	Legend         string      `json:"legend" description:"Names of series, like {{host}}"`
	Unit           string      `json:"unit" description:"As in kazami.unit of an answer of a query"`
	From           time.Time   `json:"from"`
	StepMs         int64       `json:"stepMs"`
	Series         []ChartLine `json:"series"`
	Threshold      *float64    `json:"threshold"`
	ThresholdLabel string      `json:"thresholdLabel"`
}

// ChartLine is a series of a chart.
type ChartLine struct {
	Name   string     `json:"name"`
	Values []*float64 `json:"values"`
}

var (
	reHeading = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*$`)
	rePoint   = regexp.MustCompile(`^\s*(?:[-*•+]|(\d{1,3})[.)])\s+(.+)$`)
	reTable   = regexp.MustCompile(`^\s*\|(.+)\|\s*$`)
	reRuler   = regexp.MustCompile(`^[\s|:-]+$`)
	reLink    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	reBare    = regexp.MustCompile(`^(?:[-*+•_#` + "`" + `]+|\d{1,3}[.)])$`)
)

// plainLinks leaves only the text of links: the model must not lead people to other sites.
func plainLinks(s string) string { return reLink.ReplaceAllString(s, "$1") }

// parse turns the text of a model into blocks. The text may still be on its way: then the last
// block is not complete.
func parse(text string, links linker) (out []Block) {
	var para []string
	closePara := func() {
		if len(para) > 0 {
			out = append(out, Block{Type: "text", Text: plainLinks(strings.Join(para, " "))})
			para = nil
		}
	}
	point := func(s string, ordered bool) {
		closePara()
		if n := len(out); n > 0 && out[n-1].Type == "bullets" && out[n-1].Ordered == ordered {
			out[n-1].Points = append(out[n-1].Points, plainLinks(s))
			return
		}
		out = append(out, Block{Type: "bullets", Ordered: ordered, Points: []string{plainLinks(s)}})
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	afterPoint := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		wasPoint := afterPoint
		afterPoint = false
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			closePara()
			kind, body := strings.ToLower(strings.TrimSpace(strings.TrimLeft(trimmed, "`"))), []string{}
			closed := false
			for i++; i < len(lines); i++ {
				if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
					closed = true
					break
				}
				body = append(body, lines[i])
			}
			if b := fenced(kind, strings.Join(body, "\n"), closed, links); b != nil {
				out = append(out, *b)
			}
			continue
		}
		if trimmed == "" || reBare.MatchString(trimmed) {
			closePara()
			continue
		}
		if m := reHeading.FindStringSubmatch(trimmed); m != nil {
			closePara()
			out = append(out, Block{Type: "heading", Text: strings.Trim(plainLinks(m[1]), "*`: ")})
			continue
		}
		if m := rePoint.FindStringSubmatch(line); m != nil {
			point(m[2], m[1] != "")
			afterPoint = true
			continue
		}
		if m := reTable.FindStringSubmatch(line); m != nil {
			if !reRuler.MatchString(line) {
				cells := strings.Split(m[1], "|")
				for k := range cells {
					cells[k] = strings.TrimSpace(cells[k])
				}
				point(strings.Join(cells, " · "), false)
			}
			continue
		}
		if wasPoint && strings.HasPrefix(line, "  ") { // the point goes on
			last := &out[len(out)-1]
			last.Points[len(last.Points)-1] += " " + plainLinks(trimmed)
			afterPoint = true
			continue
		}
		para = append(para, trimmed)
	}
	closePara()
	return out
}

const maxRows = 20

// fenced reads a block that the model writes as JSON, or a piece of code.
func fenced(kind, body string, closed bool, links linker) *Block {
	switch kind {
	case "metrics":
		var in struct {
			Title string
			Rows  []struct{ Label, Value, Change, Tone, Link string }
		}
		if !closed || json.Unmarshal([]byte(body), &in) != nil || len(in.Rows) == 0 {
			return nil
		}
		b := &Block{Type: kind, Title: in.Title}
		for _, r := range in.Rows[:min(len(in.Rows), maxRows)] {
			if r.Tone != "good" && r.Tone != "bad" {
				r.Tone = "neutral"
			}
			b.Metrics = append(b.Metrics, MetricRow{Label: r.Label, Value: r.Value, Change: r.Change, Tone: r.Tone, Link: links.of(r.Link)})
		}
		return b
	case "verdict":
		var in struct {
			Title string
			Rows  []AreaRow
		}
		if !closed || json.Unmarshal([]byte(body), &in) != nil || len(in.Rows) == 0 {
			return nil
		}
		b := &Block{Type: kind, Title: in.Title}
		for _, r := range in.Rows[:min(len(in.Rows), maxRows)] {
			if r.Status != "ok" && r.Status != "crit" {
				r.Status = "warn"
			}
			b.Areas = append(b.Areas, r)
		}
		return b
	case "next":
		var in []struct{ Label, Question, Link string }
		if !closed || json.Unmarshal([]byte(body), &in) != nil {
			return nil
		}
		b := &Block{Type: kind}
		for _, n := range in[:min(len(in), 5)] {
			step := NextStep{Label: n.Label, Question: n.Question, Link: links.of(n.Link)}
			if step.Link != nil {
				step.Question = ""
			}
			if step.Label != "" && (step.Link != nil || step.Question != "") {
				b.Next = append(b.Next, step)
			}
		}
		if len(b.Next) == 0 {
			return nil
		}
		return b
	}
	if strings.TrimSpace(body) == "" {
		return nil
	}
	return &Block{Type: "code", Text: body}
}

// linker turns references of the model into pages of the UI. Anything else is dropped.
type linker struct {
	now time.Time
	loc *time.Location
}

func hostLink(host string) *Link { return &Link{Path: "/hosts/" + url.PathEscape(host)} }

func containerLink(host, name string) *Link {
	return &Link{Path: "/hosts/" + url.PathEscape(host) + "/containers/" + url.PathEscape(name)}
}

func metricsLink(query string, from, to time.Time) *Link {
	l := &Link{Path: "/metrics", Query: map[string]string{"q": query}}
	if !from.IsZero() {
		l.Query["from"], l.Query["to"] = strconv.FormatInt(from.Unix(), 10), strconv.FormatInt(to.Unix(), 10)
	}
	return l
}

func (k linker) of(ref string) *Link {
	kind, rest, _ := strings.Cut(strings.TrimSpace(ref), ":")
	switch kind {
	case "host":
		if rest != "" && !strings.Contains(rest, "/") {
			return hostLink(rest)
		}
	case "container":
		if host, name, ok := strings.Cut(rest, "/"); ok && host != "" && name != "" && !strings.Contains(name, "/") {
			return containerLink(host, name)
		}
	case "trace":
		if reTrace.MatchString(rest) {
			return &Link{Path: "/traces/" + rest}
		}
	case "metrics":
		if rest != "" {
			return metricsLink(rest, time.Time{}, time.Time{})
		}
	case "logs":
		l := &Link{Path: "/logs", Query: map[string]string{}}
		q, err := url.ParseQuery(rest)
		if err != nil {
			return l
		}
		for _, name := range []string{"host", "name", "level", "type", "project", "q"} {
			if v := strings.Join(q[name], ","); v != "" {
				l.Query[name] = v
			}
		}
		from, err1 := k.when(q.Get("from"), time.Time{})
		to, err2 := k.when(q.Get("to"), k.now)
		if err1 == nil && err2 == nil && !from.IsZero() && from.Before(to) {
			l.Query["from"], l.Query["to"] = strconv.FormatInt(from.UnixMilli(), 10), strconv.FormatInt(to.UnixMilli(), 10)
		}
		return l
	case "hosts", "containers", "alerts", "dashboards", "sources":
		if rest == "" {
			return &Link{Path: "/" + kind}
		}
	case "alert-history":
		return &Link{Path: "/alerts", Query: map[string]string{"tab": "history"}}
	}
	return nil
}

var reTrace = regexp.MustCompile(`^[0-9a-f]{32}$`)

var reAgo = regexp.MustCompile(`^(?:now)?\s*-\s*(\d{1,6})\s*([smhdw])$`)

var units = map[string]time.Duration{"s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour, "w": 7 * 24 * time.Hour}

type badTime string

func (e badTime) Error() string {
	return "cannot understand the time " + strconv.Quote(string(e)) + `: use "now", "-30m", "-2h", "-7d" or "2006-01-02 15:04"`
}

// when reads a moment as models write it.
func (k linker) when(text string, empty time.Time) (time.Time, error) {
	text = strings.TrimSpace(text)
	switch text {
	case "":
		return empty, nil
	case "now":
		return k.now, nil
	}
	if m := reAgo.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1]) // digits only
		if unit := units[m[2]]; time.Duration(n) < 10*365*24*time.Hour/unit {
			return k.now.Add(-time.Duration(n) * unit), nil
		}
		return empty, badTime(text)
	}
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02T15:04", time.DateOnly} {
		if t, err := time.ParseInLocation(layout, text, k.loc); err == nil {
			return t, nil
		}
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil && n > 1e9 {
		if n > 1e11 {
			return time.UnixMilli(n), nil
		}
		return time.Unix(n, 0), nil
	}
	return empty, badTime(text)
}
