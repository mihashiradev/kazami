package ingest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/textparse"

	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	scrapeAccept  = "application/openmetrics-text;version=1.0.0;q=0.9,text/plain;version=0.0.4;q=0.5,*/*;q=0.1"
	maxScrape     = 32 << 20 // bytes of one answer
	maxScraped    = 100_000  // series of one answer
	reloadTargets = 30 * time.Second
)

// Target is an address that the hub reads.
type Target struct {
	Org, Source, Name string
	URL               string
	Interval, Timeout time.Duration
	Auth, User        string // auth: none, basic or bearer
	Secret            string
}

// ScrapeResult tells how a reading went.
type ScrapeResult struct {
	OK         bool   `json:"ok"`
	Status     int    `json:"status" description:"HTTP status, 0 if there was no answer"`
	DurationMs int64  `json:"durationMs"`
	Samples    int    `json:"samples"`
	Metrics    int    `json:"metrics" description:"Different names of metrics"`
	Error      string `json:"error"`
}

// instanceOf is the label instance of a target: its host and port.
func instanceOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.Port() != "" {
		return u.Host
	}
	port := "80"
	if u.Scheme == "https" {
		port = "443"
	}
	return u.Hostname() + ":" + port
}

// fetch reads a target and turns the answer into a batch.
func (s *Service) fetch(ctx context.Context, t Target, lang i18n.Lang) (ScrapeResult, Batch) {
	started := time.Now()
	var res ScrapeResult
	var b Batch
	fail := func(text string) (ScrapeResult, Batch) {
		res.DurationMs, res.Error = time.Since(started).Milliseconds(), text
		return res, b
	}
	ctx, cancel := context.WithTimeout(ctx, t.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL, nil)
	if err != nil {
		return fail(err.Error())
	}
	req.Header.Set("Accept", scrapeAccept)
	req.Header.Set("User-Agent", "Kazami")
	req.Header.Set("X-Prometheus-Scrape-Timeout-Seconds", fmt.Sprint(t.Timeout.Seconds()))
	switch t.Auth {
	case "basic":
		req.SetBasicAuth(t.User, t.Secret)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+t.Secret)
	}
	client := s.Net
	client.Timeout = t.Timeout
	resp, err := client.Client().Do(req)
	if err != nil {
		if errors.Is(err, safenet.ErrBlocked) {
			return fail(err.Error())
		}
		return fail(i18n.T(lang, *check.Network(err)))
	}
	defer func() { _ = resp.Body.Close() }()
	res.Status = resp.StatusCode
	if resp.StatusCode/100 != 2 {
		return fail(fmt.Sprintf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode)))
	}
	select {
	case s.reads <- struct{}{}:
		defer func() { <-s.reads }()
	case <-ctx.Done():
		return fail("the hub is busy")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxScrape+1))
	if err != nil {
		return fail(i18n.T(lang, *check.Network(err)))
	}
	if len(raw) > maxScrape {
		return fail("the answer is larger than 32 MB")
	}
	b, err = parseScrape(raw, resp.Header.Get("Content-Type"), started.UnixMilli(), t)
	if err != nil {
		return fail(err.Error())
	}
	res.OK, res.DurationMs, res.Samples = true, time.Since(started).Milliseconds(), len(b.Series)
	names := map[string]bool{}
	for _, one := range b.Series {
		for _, l := range one.Labels {
			if l.Name == model.MetricNameLabel {
				names[l.Value] = true
			}
		}
	}
	res.Metrics = len(names)
	return res, b
}

// parseScrape reads the text formats of Prometheus and OpenMetrics.
func parseScrape(raw []byte, contentType string, now int64, t Target) (Batch, error) {
	p, err := textparse.New(raw, contentType, nil, textparse.ParserOptions{FallbackContentType: "text/plain", IgnoreNativeHistograms: true})
	if p == nil {
		return Batch{}, err
	}
	var b Batch
	instance := instanceOf(t.URL)
	types := map[string]string{}
	helps := map[string]string{}
	for {
		entry, err := p.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return b, fmt.Errorf("the answer cannot be read: %w", err)
		}
		switch entry {
		case textparse.EntryType:
			name, kind := p.Type()
			types[string(name)] = string(kind)
		case textparse.EntryHelp:
			name, text := p.Help()
			helps[string(name)] = string(text)
		case textparse.EntrySeries:
			if len(b.Series) >= maxScraped {
				return b, fmt.Errorf("the target has more than %d series", maxScraped)
			}
			_, ts, v := p.Series()
			var ls labels.Labels
			p.Labels(&ls)
			at := now
			if ts != nil {
				at = *ts
			}
			b.Series = append(b.Series, Series{Labels: withTarget(ls, t.Name, instance), Points: []metrics.Point{{T: at, V: v}}})
		default:
		}
	}
	for name, kind := range types {
		b.Meta = append(b.Meta, Meta{Name: name, Type: kind, Help: helps[name]})
	}
	return b, nil
}

// withTarget adds the labels job and instance. Labels of a target with these names keep their
// values under exported_job and exported_instance, as in Prometheus.
func withTarget(ls labels.Labels, job, instance string) []labels.Label {
	out := make([]labels.Label, 0, ls.Len()+2)
	ls.Range(func(l labels.Label) {
		if l.Name == "job" || l.Name == "instance" {
			l.Name = "exported_" + l.Name
		}
		out = append(out, l)
	})
	return append(out, labels.Label{Name: "job", Value: job}, labels.Label{Name: "instance", Value: instance})
}

// scrapeSeries are the series that the hub adds to every reading of a target.
func scrapeSeries(t Target, at int64, res ScrapeResult) []Series {
	up := 0.0
	if res.OK {
		up = 1
	}
	one := func(name string, v float64) Series {
		return Series{Labels: []labels.Label{{Name: model.MetricNameLabel, Value: name}, {Name: "job", Value: t.Name}, {Name: "instance", Value: instanceOf(t.URL)}}, Points: []metrics.Point{{T: at, V: v}}}
	}
	return []Series{one("up", up), one("scrape_duration_seconds", float64(res.DurationMs)/1000), one("scrape_samples_scraped", float64(res.Samples))}
}

// CheckTarget reads a target once and writes nothing: the wizard shows whether it answers.
func (s *Service) CheckTarget(ctx context.Context, t Target, lang i18n.Lang) ScrapeResult {
	res, _ := s.fetch(ctx, t, lang)
	return res
}

// ScrapeNow reads a target of a source and writes what it has given.
func (s *Service) ScrapeNow(ctx context.Context, t Target, lang i18n.Lang) (ScrapeResult, error) {
	src, err := s.sourceByID(ctx, t.Org, t.Source)
	if err != nil {
		return ScrapeResult{}, err
	}
	return s.scrape(ctx, src, t, lang)
}

func (s *Service) sourceByID(ctx context.Context, org, sourceID string) (*source, error) {
	row, err := s.Store.Read().FindSourceByID(ctx, db.FindSourceByIDParams{OrgID: org, ID: sourceID})
	if err != nil {
		return nil, err
	}
	return sourceOfRow(row.Source, row.StoreID, s.Now())
}

func (s *Service) scrape(ctx context.Context, src *source, t Target, lang i18n.Lang) (ScrapeResult, error) {
	started := s.Now()
	res, b := s.fetch(ctx, t, lang)
	if ok, _ := src.keep(); !ok {
		return res, nil
	}
	b.Series = append(b.Series, scrapeSeries(t, started.UnixMilli(), res)...)
	k := &key{id: "scrape:" + src.id, org: src.org}
	if _, err := s.writeSource(ctx, "scrape", k, src, b, Seen{Addr: instanceOf(t.URL)}); err != nil {
		return res, err
	}
	at := started.UnixMilli()
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.SetScrapeResult(ctx, db.SetScrapeResultParams{LastAt: &at, LastMs: res.DurationMs, LastSamples: int64(res.Samples), LastError: res.Error, OrgID: src.org, SourceID: src.id})
	})
	return res, err
}

// scraper reads the targets of all organizations.
type scraper struct {
	mu      sync.Mutex
	running map[string]running // by source
	wake    chan struct{}
}

type running struct {
	target Target
	stop   context.CancelFunc
}

// WakeScrapes makes the hub read the list of targets again: one has changed.
func (s *Service) WakeScrapes() {
	select {
	case s.scraper.wake <- struct{}{}:
	default:
	}
}

// RunScrapes reads targets until ctx is done.
func (s *Service) RunScrapes(ctx context.Context) error {
	tick := time.NewTicker(reloadTargets)
	defer tick.Stop()
	defer func() {
		s.scraper.mu.Lock()
		defer s.scraper.mu.Unlock()
		for _, r := range s.scraper.running {
			r.stop()
		}
	}()
	for {
		if err := s.reloadTargets(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "targets of scrape are not read", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		case <-s.scraper.wake:
		}
	}
}

func (s *Service) reloadTargets(ctx context.Context) error {
	rows, err := s.Store.Read().ListScrapeTargets(ctx)
	if err != nil {
		return err
	}
	want := map[string]Target{}
	for _, r := range rows {
		t := Target{
			Org: r.ScrapeTarget.OrgID, Source: r.ScrapeTarget.SourceID, Name: r.Name, URL: r.ScrapeTarget.Url, Auth: r.ScrapeTarget.Auth, User: r.ScrapeTarget.Username,
			Interval: time.Duration(r.ScrapeTarget.IntervalS) * time.Second, Timeout: time.Duration(r.ScrapeTarget.TimeoutS) * time.Second,
		}
		if !r.ScrapeTarget.Secret.IsZero() {
			if t.Secret, err = s.Keys.Open(TargetAAD(t.Source), r.ScrapeTarget.Secret); err != nil {
				return err
			}
		}
		if r.PausedAt == nil && r.RejectedAt == nil {
			want[t.Source] = t
		}
	}
	s.scraper.mu.Lock()
	defer s.scraper.mu.Unlock()
	for id, r := range s.scraper.running {
		if t, ok := want[id]; !ok || t != r.target {
			r.stop()
			delete(s.scraper.running, id)
		}
	}
	for id, t := range want {
		if _, ok := s.scraper.running[id]; ok {
			continue
		}
		run, stop := context.WithCancel(ctx)
		s.scraper.running[id] = running{t, stop}
		go s.loop(run, t)
	}
	return nil
}

// TargetAAD binds the secret of a target to its source.
func TargetAAD(sourceID string) string { return crypto.AAD("scrape_targets", "secret", sourceID) }

// loop reads one target at its interval. The first reading waits for a part of the interval, so
// that the targets of a hub do not all come at once.
func (s *Service) loop(ctx context.Context, t Target) {
	offset := time.Duration(int64(fnv(t.Source)) % int64(t.Interval))
	wait := time.NewTimer(offset)
	defer wait.Stop()
	select {
	case <-ctx.Done():
		return
	case <-wait.C:
	}
	tick := time.NewTicker(t.Interval)
	defer tick.Stop()
	for {
		src, err := s.sourceByID(ctx, t.Org, t.Source)
		if err == nil {
			_, err = s.scrape(ctx, src, t, i18n.Default)
		}
		if err != nil && ctx.Err() == nil {
			s.Log.WarnContext(ctx, "a target is not read", "source", t.Source, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func fnv(s string) uint32 {
	h := uint32(2166136261)
	for i := range len(s) {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}
