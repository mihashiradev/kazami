// Package scrape reads the metrics of other programs of the machine for the hub: their ports do not
// have to be open to anybody else. What to read comes from the hub; which addresses may be read at
// all is decided on the machine.
package scrape

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/model/labels"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/internal/promtext"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	// The agent has 64 MB for everything, so the limits are lower than those of the hub.
	maxAnswer = 5 << 20
	maxSeries = 20_000 // of one answer
	perBatch  = 5000   // samples in one request to the hub

	maxTargets    = 200
	maxContainers = 30 // of one target
	atOnce        = 16 // connections
	readAtOnce    = 2  // answers in the memory

	metaEvery = time.Hour

	minInterval, maxInterval = 5 * time.Second, 5 * time.Minute
)

// Tracker knows the containers of the machine.
type Tracker interface {
	Current() ([]containers.Container, string, error)
}

// Options are what the collector works with.
type Options struct {
	Containers Tracker
	// Gateways returns the addresses of tasks of Swarm that the machine can reach, by the id of the
	// container.
	Gateways func(ctx context.Context) (map[string]string, error)
	// Allow are networks outside of the machine that may be read.
	Allow []netip.Prefix
	// Exporters read databases, nil if there are none.
	Exporters Exporters
	// Secret reads a password from a file of the machine by its name.
	Secret func(name string) (string, error)
	// Push sends metrics of a source.
	Push func(source string, body []byte)
	// Changed is called when a target begins to answer or stops.
	Changed func()
	Log     *slog.Logger
}

// Collector reads targets.
type Collector struct {
	Options
	slots, reads chan struct{}
	local        func() []netip.Prefix // tests replace it

	mu      sync.Mutex
	want    []*agentproto.ScrapeTarget
	status  map[string]*agentproto.ScrapeStatus
	last    map[string][]place // where a target was the last time
	changed chan struct{}
}

// New makes a collector.
func New(o Options) *Collector {
	return &Collector{
		Options: o, slots: make(chan struct{}, atOnce), reads: make(chan struct{}, readAtOnce), local: interfaces,
		status: map[string]*agentproto.ScrapeStatus{}, last: map[string][]place{}, changed: make(chan struct{}, 1),
	}
}

// Apply takes the whole list of targets from the hub.
func (c *Collector) Apply(list []*agentproto.ScrapeTarget) {
	if len(list) > maxTargets {
		c.Log.Warn("the hub wants too many programs to be read, the rest is left out", "targets", len(list), "limit", maxTargets)
		list = list[:maxTargets]
	}
	c.mu.Lock()
	same := slices.EqualFunc(c.want, list, equal)
	c.want = list
	c.mu.Unlock()
	if !same {
		select {
		case c.changed <- struct{}{}:
		default:
		}
	}
}

func equal(a, b *agentproto.ScrapeTarget) bool { return proto.Equal(a, b) }

// Report tells how the last readings went.
func (c *Collector) Report() []*agentproto.ScrapeStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []*agentproto.ScrapeStatus
	for _, t := range c.want {
		if s := c.status[t.GetId()]; s != nil {
			out = append(out, s) // it is replaced and never changed
		}
	}
	return out
}

type running struct {
	target *agentproto.ScrapeTarget
	stop   context.CancelFunc
}

// Run reads targets until ctx is done.
func (c *Collector) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	defer wg.Wait()
	now := map[string]running{}
	for {
		c.mu.Lock()
		want := map[string]*agentproto.ScrapeTarget{}
		for _, t := range c.want {
			want[t.GetId()] = t
		}
		for id := range c.status {
			if want[id] == nil {
				delete(c.status, id)
			}
		}
		c.mu.Unlock()
		for id, r := range now {
			if !proto.Equal(want[id], r.target) {
				r.stop()
				delete(now, id)
			}
		}
		for id, t := range want {
			if _, ok := now[id]; ok || id == "" {
				continue
			}
			own, stop := context.WithCancel(ctx)
			now[id] = running{t, stop}
			wg.Go(func() {
				defer stop()
				c.follow(own, t)
				c.forget(t)
			})
		}
		select {
		case <-ctx.Done():
			return nil
		case <-c.changed:
		}
	}
}

// follow reads one target at its interval: at once, because a person may be waiting, and then in a
// moment of its own, so that all targets do not come together.
func (c *Collector) follow(ctx context.Context, t *agentproto.ScrapeTarget) {
	every := min(max(time.Duration(t.GetIntervalS())*time.Second, minInterval), maxInterval)
	h := fnv.New32a()
	_, _ = h.Write([]byte(t.GetId()))
	offset := time.Duration(int64(h.Sum32()) % int64(every))
	var described time.Time
	for {
		meta := time.Since(described) > metaEvery
		if c.read(ctx, t, meta) && meta {
			described = time.Now()
		}
		now := time.Now()
		next := now.Truncate(every).Add(offset)
		for next.Sub(now) < every/4 { // also when the reading took long
			next = next.Add(every)
		}
		wait := time.NewTimer(next.Sub(now))
		select {
		case <-ctx.Done():
			wait.Stop()
			return
		case <-wait.C:
		}
	}
}

// failure is why a reading did not work.
type failure struct{ code, detail string }

func (f *failure) Error() string { return strings.TrimSpace(f.code + " " + f.detail) }

// read reads all places of a target and reports how it went.
func (c *Collector) read(ctx context.Context, t *agentproto.ScrapeTarget, meta bool) bool {
	at := time.Now()
	places, err := c.places(ctx, t)
	if err == nil && isDatabase(t) {
		err = c.databases(ctx, t, places)
	}
	n := 0
	if err == nil {
		type result struct {
			samples int
			err     error
		}
		results := make([]result, len(places))
		var wg sync.WaitGroup
		for i, p := range places {
			wg.Go(func() {
				r := &results[i]
				r.samples, r.err = c.one(ctx, t, p, at, meta && i == 0)
			})
		}
		wg.Wait()
		for _, r := range results {
			n, err = n+r.samples, cmp.Or(err, r.err)
		}
	}
	if ctx.Err() != nil || errors.Is(err, errNotYet) {
		return false
	}
	c.nobody(t, places, at)
	s := &agentproto.ScrapeStatus{Id: t.GetId(), AtMs: at.UnixMilli(), DurationMs: time.Since(at).Milliseconds(), Samples: uint32(n)}
	var why *failure
	if errors.As(err, &why) {
		s.Code, s.Detail = why.code, why.detail
	}
	c.mu.Lock()
	old := c.status[t.GetId()]
	wanted := slices.ContainsFunc(c.want, func(one *agentproto.ScrapeTarget) bool { return equal(one, t) })
	if wanted {
		c.status[t.GetId()] = s
	}
	c.mu.Unlock()
	if wanted && (old == nil || old.GetCode() != s.GetCode() || old.GetDetail() != s.GetDetail()) {
		if s.GetCode() != "" {
			c.Log.Warn("a program does not give its metrics", "program", t.GetName(), "address", t.GetUrl(), "error", why.Error())
		}
		c.Changed()
	}
	return err == nil
}

// one reads one place of a target and sends what it has given.
func (c *Collector) one(ctx context.Context, t *agentproto.ScrapeTarget, p place, at time.Time, meta bool) (int, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	started := time.Now()
	n, batches, err := c.fetch(ctx, t, p, at, meta)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	up := 0.0
	if len(batches) > 0 || err == nil { // a user without some rights gives a part
		up = 1
		for _, b := range batches {
			c.Push(t.GetId(), b)
		}
	}
	var own []wire.Sample
	if k, ok := kinds[t.GetType()]; ok && up == 0 {
		own = append(own, wire.Sample{Name: k.up})
	}
	for name, v := range map[string]float64{"up": up, "scrape_duration_seconds": time.Since(started).Seconds(), "scrape_samples_scraped": float64(n)} {
		own = append(own, wire.Sample{Name: name, Value: v})
	}
	c.Push(t.GetId(), snappy.Encode(nil, wire.Metrics(at.UnixMilli(), p.labels, own, nil)))
	return n, err
}

var ownLabels = promtext.Exported("job", "instance", "container", "service", "compose")

// fetch reads a place and encodes the answer for the hub. Nothing of a broken answer is sent.
func (c *Collector) fetch(ctx context.Context, t *agentproto.ScrapeTarget, p place, at time.Time, meta bool) (int, [][]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeoutOf(t))
	defer cancel()
	if isDatabase(t) {
		raw, why := c.ask(ctx, t, p)
		if len(raw) == 0 {
			return 0, nil, why
		}
		n, out, err := c.encode(raw, plainText, p, at, meta)
		return n, out, cmp.Or(err, why)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.GetUrl(), nil)
	if err != nil {
		return 0, nil, &failure{code: agentproto.ScrapeFailed}
	}
	req.Header.Set("Accept", promtext.Accept)
	req.Header.Set("User-Agent", "Kazami")
	req.Header.Set("X-Prometheus-Scrape-Timeout-Seconds", fmt.Sprint(timeoutOf(t).Seconds()))
	switch t.GetAuth() {
	case "basic":
		req.SetBasicAuth(t.GetUsername(), t.GetSecret())
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+t.GetSecret())
	}
	res, err := c.client(p).Do(req)
	if err != nil {
		return 0, nil, explain(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 != 2 {
		return 0, nil, &failure{agentproto.ScrapeHTTP, strconv.Itoa(res.StatusCode)}
	}
	select {
	case c.reads <- struct{}{}:
		defer func() { <-c.reads }()
	case <-ctx.Done():
		return 0, nil, explain(ctx.Err())
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return 0, nil, explain(err)
	}
	if len(raw) > maxAnswer {
		return 0, nil, &failure{agentproto.ScrapeTooBig, strconv.Itoa(maxAnswer >> 20)}
	}
	kind := res.Header.Get("Content-Type")
	if t.GetType() == agentproto.TypeNginx {
		kind = plainText
		if raw, err = nginxMetrics(raw); err != nil {
			return 0, nil, err
		}
	}
	return c.encode(raw, kind, p, at, meta)
}

// encode turns an answer into requests to the hub.
func (c *Collector) encode(raw []byte, contentType string, p place, at time.Time, meta bool) (int, [][]byte, error) {
	var out [][]byte
	var body wire.Request
	n := 0
	flush := func() {
		if len(body.Bytes()) > 0 {
			out = append(out, snappy.Encode(nil, body.Bytes()))
			body.Reset()
		}
	}
	now := at.UnixMilli()
	described, err := promtext.Read(raw, contentType, maxSeries, func(ls labels.Labels, ts *int64, v float64) {
		ls.Range(func(l labels.Label) { body.Label(ownLabels(ls, l.Name), l.Value) })
		for _, l := range p.labels {
			body.Label(l.Name, l.Value)
		}
		when := now
		if ts != nil {
			when = *ts
		}
		body.Sample(when, v)
		n++
		if body.Len() >= perBatch {
			flush()
		}
	})
	switch {
	case errors.Is(err, promtext.ErrTooMany):
		return 0, nil, &failure{agentproto.ScrapeTooMany, strconv.Itoa(maxSeries)}
	case err != nil:
		return 0, nil, &failure{code: agentproto.ScrapeFormat}
	}
	if meta {
		for _, m := range described {
			body.Meta(wire.Meta{Name: m.Name, Type: wire.TypeOf(m.Type), Help: m.Help})
		}
	}
	flush()
	return n, out, nil
}

// portOf is the port of an address.
func portOf(u *url.URL) string {
	return cmp.Or(u.Port(), kinds[u.Scheme].port, map[string]string{"https": "443"}[u.Scheme], "80")
}
