package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mihashiradev/kazami/agent/deliver"
)

const (
	readEvery   = 5 * time.Second
	profileTime = 30 * time.Second
)

type timing struct {
	took   []time.Duration
	bytes  int64
	errors map[string]int
	late   int
}

// stats counts what was sent and how long it took.
type stats struct {
	points, lines, lineBytes atomic.Int64

	mu      sync.Mutex
	started time.Time
	sends   map[string]*timing
	pages   map[string]*timing
}

func newStats() *stats {
	s := &stats{}
	s.reset()
	return s
}

func (s *stats) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started, s.sends, s.pages = time.Now(), map[string]*timing{}, map[string]*timing{}
	s.points.Store(0)
	s.lines.Store(0)
	s.lineBytes.Store(0)
}

// of returns a line of a table, the lock is held.
func of(all map[string]*timing, name string) *timing {
	t := all[name]
	if t == nil {
		t = &timing{errors: map[string]int{}}
		all[name] = t
	}
	return t
}

func (s *stats) sent(kind string, took time.Duration, bytes int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := of(s.sends, kind)
	t.took = append(t.took, took)
	t.bytes += int64(bytes)
	if err != nil {
		text := "no answer"
		if n := deliver.StatusOf(err); n != 0 {
			text = strconv.Itoa(n)
		}
		if t.errors[text]++; t.errors[text] <= 3 {
			fmt.Fprintf(os.Stderr, "%s: %v\n", kind, err)
		}
	}
}

func (s *stats) late(kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	of(s.sends, kind).late++
}

func (s *stats) page(name string, took time.Duration, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := of(s.pages, name)
	t.took = append(t.took, took)
	if err != nil {
		if t.errors["failed"]++; t.errors["failed"] <= 3 {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		}
	}
}

func (t *timing) row(name string) string {
	slices.Sort(t.took)
	at := func(share float64) string {
		return t.took[int(share*float64(len(t.took)-1))].Round(100 * time.Microsecond).String()
	}
	var failed []string
	for _, code := range slices.Sorted(maps.Keys(t.errors)) {
		failed = append(failed, fmt.Sprintf("%s: %d", code, t.errors[code]))
	}
	if len(t.took) == 0 {
		return fmt.Sprintf("| %s | 0 | — | — | — | — |\n", name)
	}
	return fmt.Sprintf("| %s | %d | %s | %s | %s | %s |\n", name, len(t.took), at(0.5), at(0.95), at(1), strings.Join(failed, ", "))
}

// watcher reads the metrics of the hub itself.
type watcher struct {
	o      options
	s      *stats
	stop   context.CancelFunc
	done   chan struct{}
	first  map[string]float64
	last   map[string]float64
	peak   float64
	memory []float64
	from   time.Time
	to     time.Time
}

func newWatcher(o options, s *stats) *watcher {
	return &watcher{o: o, s: s, done: make(chan struct{}), stop: func() {}}
}

func (w *watcher) get(ctx context.Context, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(w.o.hubMetrics, "/")+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, errors.New(path + ": " + res.Status)
	}
	return res.Body, nil
}

func (w *watcher) read(ctx context.Context) {
	body, err := w.get(ctx, "/metrics")
	if err != nil {
		if ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "metrics of the hub:", err)
		}
		return
	}
	defer func() { _ = body.Close() }()
	now := map[string]float64{}
	for lines := bufio.NewScanner(body); lines.Scan(); {
		name, value, _ := strings.Cut(lines.Text(), " ")
		if strings.HasPrefix(name, "#") {
			continue
		}
		if v, err := strconv.ParseFloat(value[strings.LastIndex(value, " ")+1:], 64); err == nil {
			now[name] = v
		}
	}
	if w.first == nil {
		w.first, w.from = now, time.Now()
	}
	w.last, w.to = now, time.Now()
	w.memory = append(w.memory, now["process_resident_memory_bytes"])
	w.peak = max(w.peak, now["process_resident_memory_bytes"])
}

func (w *watcher) start(ctx context.Context) {
	if w.o.hubMetrics == "" {
		close(w.done)
		return
	}
	ctx, w.stop = context.WithCancel(ctx)
	go func() {
		defer close(w.done)
		for ctx.Err() == nil {
			w.read(ctx)
			wait(ctx, readEvery)
		}
	}()
}

func (w *watcher) finish() {
	w.stop()
	<-w.done
	if w.o.hubMetrics != "" {
		w.read(context.Background())
		w.save(context.Background(), "/debug/pprof/heap", "heap.pprof")
	}
}

// profile takes a profile of the processor in the middle of the run.
func (w *watcher) profile(ctx context.Context) {
	if w.o.hubMetrics == "" || w.o.out == "" || w.o.duration < 2*profileTime {
		return
	}
	wait(ctx, (w.o.duration-profileTime)/2)
	w.save(ctx, fmt.Sprintf("/debug/pprof/profile?seconds=%d", int(profileTime.Seconds())), "cpu.pprof")
}

func (w *watcher) save(ctx context.Context, path, name string) {
	if w.o.out == "" {
		return
	}
	err := func() error {
		body, err := w.get(ctx, path)
		if err != nil {
			return err
		}
		defer func() { _ = body.Close() }()
		raw, err := io.ReadAll(body)
		if err != nil {
			return err
		}
		return write(w.o.out, name, raw)
	}()
	if err != nil {
		fmt.Fprintln(os.Stderr, "profile:", err)
	}
}

func write(dir, name string, raw []byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), raw, 0o600)
}

// change is how much a counter of the hub grew, all its labels together.
func (w *watcher) change(name string) (n float64) {
	for k, v := range w.last {
		if base, _, _ := strings.Cut(k, "{"); base == name {
			n += v - w.first[k]
		}
	}
	return n
}

func (s *stats) report(o options, f *fleet, w *watcher, system string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	took := time.Since(s.started).Seconds()
	var b strings.Builder
	fmt.Fprintf(&b, "# Load of the hub\n\n%d hosts, %d containers, %d projects in %d organizations, %d series every %s, %d people, %.0f s, %s\n\n",
		o.hosts, o.hosts*o.containers, o.projects, o.orgs, f.series(), o.interval, o.users, took, system)
	fmt.Fprintf(&b, "- Points: %.0f per second\n- Logs: %.0f lines per second, %.0f GB a day\n",
		float64(s.points.Load())/took, float64(s.lines.Load())/took, float64(s.lineBytes.Load())/took*86400/1e9)
	rejected := 0.0
	if w.last != nil {
		seconds := w.to.Sub(w.from).Seconds()
		slices.Sort(w.memory)
		rejected = w.change("kazami_ingest_rejected_total")
		fmt.Fprintf(&b, "- Processor of the hub: %.2f cores on average\n- Memory of the hub: %.2f GB in the middle, %.2f GB at most\n- Series in the hub: %.0f\n- Refused by the hub: %.0f\n- Rules of alerts: %.0f ms on average for an organization, %.0f failed\n",
			w.change("process_cpu_seconds_total")/seconds, w.memory[len(w.memory)/2]/1e9, w.peak/1e9, w.last["kazami_head_series"], rejected,
			1000*w.change("kazami_rule_eval_duration_seconds_sum")/max(1, w.change("kazami_rule_eval_duration_seconds_count")), w.change("kazami_rule_eval_failures_total"))
	}
	failed := 0
	table := func(title string, all map[string]*timing) {
		fmt.Fprintf(&b, "\n| %s | Requests | Median | 95 %% | Worst | Failed |\n| --- | --- | --- | --- | --- | --- |\n", title)
		for _, name := range slices.Sorted(maps.Keys(all)) {
			b.WriteString(all[name].row(name))
			for code, n := range all[name].errors {
				if code != "429" { // the hub asked to repeat later, and it was repeated
					failed += n
				}
			}
			if n := all[name].late; n > 0 {
				fmt.Fprintf(&b, "| %s, started late | %d | | | | |\n", name, n)
			}
		}
	}
	table("Data", s.sends)
	table("Pages", s.pages)
	fmt.Print("\n", b.String())
	if o.out != "" {
		if err := write(o.out, "report.md", []byte(b.String())); err != nil {
			return err
		}
	}
	if failed > 0 || rejected > 0 {
		return fmt.Errorf("%d requests failed, %.0f points and lines were refused", failed, rejected)
	}
	return nil
}
