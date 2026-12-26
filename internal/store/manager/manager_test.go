package manager

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/internal/store/traces"
	"github.com/mihashiradev/kazami/internal/store/vlog"
)

const day = 24 * time.Hour

type fixture struct {
	*Manager
	dir  string
	now  atomic.Int64
	mu   sync.Mutex
	keep map[Key]time.Duration
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{dir: t.TempDir(), keep: map[Key]time.Duration{}}
	f.now.Store(time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC).UnixMilli())
	f.start(t)
	return f
}

func (f *fixture) start(t *testing.T) {
	f.Manager = New(Options{
		Dir: f.dir, Log: slog.New(slog.DiscardHandler), Now: f.time, ProjectSeries: 100, OrgSeries: 1000,
		Retention: func(_ context.Context, k Key) (Keep, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if d, ok := f.keep[k]; ok {
				return Keep{Metrics: metrics.Keep{For: d}, Logs: d, Traces: d}, nil
			}
			return Keep{}, ErrUnknown
		},
	})
	m := f.Manager
	t.Cleanup(func() { _ = m.Close(context.Background()) })
}

func (f *fixture) time() time.Time { return time.UnixMilli(f.now.Load()) }

func (f *fixture) pass(d time.Duration) { f.now.Add(d.Milliseconds()) }

func (f *fixture) project(org, store string, keep time.Duration) Key {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := Key{org, store}
	f.keep[k] = keep
	return k
}

func (f *fixture) forget(k Key) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.keep, k)
}

func (f *fixture) put(t *testing.T, k Key, v float64) {
	t.Helper()
	ref, err := f.Write(t.Context(), k)
	require.NoError(t, err)
	defer ref.Release()
	bad, err := ref.Append(t.Context(), []metrics.Series{{Labels: labels.FromStrings("__name__", "m"), Points: []metrics.Point{{T: f.now.Load(), V: v}}}})
	require.NoError(t, err)
	require.Empty(t, bad)
}

func (f *fixture) get(t *testing.T, k Key) float64 {
	t.Helper()
	ref, err := f.Read(t.Context(), k)
	require.NoError(t, err)
	defer ref.Release()
	e := metrics.NewEngine(slog.New(slog.DiscardHandler), 1, 0)
	x, err := e.Parse("last_over_time(m[3h])")
	require.NoError(t, err)
	res, err := e.Instant(t.Context(), []metrics.Source{{Store: ref.Store}}, x, f.time())
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)
	return res.Rows[0].Points[0].V
}

func TestOpenOnDemand(t *testing.T) {
	f := newFixture(t)
	k := f.project("org", "a", 7*day)
	_, err := f.Read(t.Context(), k)
	require.ErrorIs(t, err, ErrNoData)
	require.NoDirExists(t, filepath.Join(f.dir, "data"), "a query does not create anything")
	_, err = f.Write(t.Context(), Key{"org", "nope"})
	require.ErrorIs(t, err, ErrUnknown)

	f.put(t, k, 1)
	require.Equal(t, 1.0, f.get(t, k))
	require.Equal(t, Stats{Metrics: Kind{Open: 1}, Series: 1}, f.Stats())
	size, err := f.Size(k)
	require.NoError(t, err)
	require.Positive(t, size.Metrics)
}

func TestIdleStoresClose(t *testing.T) {
	f := newFixture(t)
	a, b := f.project("org", "a", 7*day), f.project("org", "b", 7*day)
	f.put(t, a, 1)
	f.put(t, b, 2)
	f.pass(59 * time.Minute)
	f.CloseIdle(t.Context())
	require.Equal(t, 2, f.Stats().Metrics.Open)

	f.pass(2 * time.Minute)
	require.Equal(t, 2.0, f.get(t, b)) // somebody is looking at this one
	held, err := f.Read(t.Context(), a)
	require.NoError(t, err)
	f.pass(11 * time.Minute)
	f.CloseIdle(t.Context())
	require.Equal(t, 1, f.Stats().Metrics.Open, "a store in use stays open")
	held.Release()
	held.Release() // harmless
	f.CloseIdle(t.Context())
	require.Equal(t, 0, f.Stats().Metrics.Open)
	require.Equal(t, 1.0, f.get(t, a))
}

func TestDeletedProjectGoesToTrash(t *testing.T) {
	f := newFixture(t)
	k, other := f.project("org", "a", 7*day), f.project("org", "b", 7*day)
	f.put(t, k, 1)
	f.put(t, other, 2)

	query, err := f.Read(t.Context(), k)
	require.NoError(t, err)
	done := make(chan error, 1)
	f.forget(k)
	go func() { done <- f.Drop(context.Background(), k) }()
	select {
	case err := <-done:
		t.Fatalf("the store was taken away from a running query: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	query.Release()
	require.NoError(t, <-done)
	require.NoDirExists(t, f.path(k))
	_, err = f.Write(t.Context(), k)
	require.ErrorIs(t, err, ErrUnknown)
	require.Equal(t, 2.0, f.get(t, other))

	trashed := func() int { l, _ := os.ReadDir(filepath.Join(f.dir, "trash")); return len(l) }
	require.Equal(t, 1, trashed())
	f.pass(23 * time.Hour)
	require.NoError(t, f.Maintain(t.Context(), ""))
	require.Equal(t, 1, trashed())
	f.pass(2 * time.Hour)
	require.NoError(t, f.Maintain(t.Context(), ""))
	require.Zero(t, trashed())
}

// The hub may stop between deleting a project from the database and moving its files.
func TestLeftoversAreRemoved(t *testing.T) {
	f := newFixture(t)
	a, b := f.project("gone", "a", 7*day), f.project("org", "b", 7*day)
	f.put(t, a, 1)
	f.put(t, b, 1)
	require.NoError(t, f.Close(t.Context()))
	_, err := f.Write(t.Context(), b)
	require.ErrorIs(t, err, ErrBusy)

	f.forget(a)
	f.start(t)
	require.NoError(t, f.Maintain(t.Context(), ""))
	require.NoDirExists(t, filepath.Join(f.dir, "data", "gone"))
	require.DirExists(t, f.path(b))
	require.Zero(t, f.Stats().Metrics.Open, "the round does not leave stores open")
}

func TestRetentionPerProject(t *testing.T) {
	f := newFixture(t)
	week, month := f.project("org", "week", 7*day), f.project("org", "month", 30*day)
	f.put(t, week, 1)
	f.put(t, month, 1)
	f.pass(8 * day)
	require.NoError(t, f.Maintain(t.Context(), ""))
	require.NoDirExists(t, f.path(week))
	require.DirExists(t, f.path(month))
	f.put(t, week, 2) // the project speaks again
	require.Equal(t, 2.0, f.get(t, week))

	f.project("org", "month", 7*day)
	require.NoError(t, f.Maintain(t.Context(), "another"))
	require.DirExists(t, f.path(month))
	require.NoError(t, f.Maintain(t.Context(), "org"))
	require.NoDirExists(t, f.path(month))
	require.Equal(t, 2.0, f.get(t, week))
}

func TestBrokenStoreDoesNotHurtOthers(t *testing.T) {
	f := newFixture(t)
	bad, good := f.project("org", "bad", 7*day), f.project("org", "good", 7*day)
	// A block without its files.
	block := filepath.Join(f.path(bad), metricsDir, "01HX0000000000000000000000")
	require.NoError(t, os.MkdirAll(block, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(block, "meta.json"), []byte(`{"version":1,"ulid":"01HX0000000000000000000000","minTime":1,"maxTime":2,"compaction":{"level":1}}`), 0o600))

	_, err := f.Write(t.Context(), bad)
	require.ErrorIs(t, err, ErrBroken)
	_, err = f.Read(t.Context(), bad)
	require.ErrorIs(t, err, ErrBroken)
	require.EqualValues(t, 1, f.Stats().Metrics.Errors, "not opened again at once")
	f.put(t, good, 1)
	require.Equal(t, 1.0, f.get(t, good))

	require.NoError(t, os.RemoveAll(block))
	f.pass(2 * time.Minute)
	f.put(t, bad, 5)
	require.Equal(t, 5.0, f.get(t, bad))
}

// Stores close and open while data keeps coming: nothing may be lost or get stuck.
func TestCloseUnderLoad(t *testing.T) {
	f := newFixture(t)
	keys := []Key{f.project("org", "a", 7*day), f.project("org", "b", 7*day)}
	var wrote [2]atomic.Int64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i, k := range keys {
		for w := range 3 {
			wg.Go(func() {
				l := labels.FromStrings("__name__", "m", "w", string(rune('a'+w)))
				for {
					select {
					case <-stop:
						return
					default:
					}
					ref, err := f.Write(t.Context(), k)
					if err != nil {
						t.Error(err)
						return
					}
					bad, err := ref.Append(t.Context(), []metrics.Series{{Labels: l, Points: []metrics.Point{{T: f.now.Add(1), V: 1}}}})
					ref.Release()
					if err != nil || len(bad) > 0 {
						t.Error(err, bad)
						return
					}
					wrote[i].Add(1)
				}
			})
		}
	}
	for range 10 {
		time.Sleep(20 * time.Millisecond)
		for _, k := range keys {
			require.NoError(t, f.metrics.shut(t.Context(), k, nil, nil))
		}
	}
	close(stop)
	wg.Wait()

	e := metrics.NewEngine(slog.New(slog.DiscardHandler), 1, 0)
	x, err := e.Parse("sum(count_over_time(m[2h]))")
	require.NoError(t, err)
	for i, k := range keys {
		ref, err := f.Read(t.Context(), k)
		require.NoError(t, err)
		res, err := e.Instant(t.Context(), []metrics.Source{{Store: ref.Store}}, x, f.time())
		require.NoError(t, err)
		ref.Release()
		require.Equal(t, float64(wrote[i].Load()), res.Rows[0].Points[0].V)
	}
}

func TestLogs(t *testing.T) {
	require.NoError(t, vlog.Setup(slog.New(slog.DiscardHandler), 0))
	f := newFixture(t)
	f.now.Store(time.Now().UnixMilli()) // the engine looks at the clock of the system
	k := f.project("org", "a", 7*day)
	_, err := f.ReadLogs(t.Context(), k)
	require.ErrorIs(t, err, ErrNoData)
	put := func(message string, ago time.Duration) {
		t.Helper()
		ref, err := f.WriteLogs(t.Context(), k)
		require.NoError(t, err)
		defer ref.Release()
		require.NoError(t, ref.Write(message, []logs.Row{{Source: logs.Source{Type: logs.Container, Host: "h", Name: "c"}, Time: f.time().Add(-ago), Level: "info", Message: message}}))
		ref.Flush()
	}
	get := func() (out []string) {
		t.Helper()
		ref, err := f.ReadLogs(t.Context(), k)
		require.NoError(t, err)
		defer ref.Release()
		lines, _, err := logs.NewEngine().Search(t.Context(), ref.Store, logs.Filter{From: f.time().Add(-30 * day), To: f.time()}, 10)
		require.NoError(t, err)
		for _, l := range lines {
			out = append(out, l.Message)
		}
		return out
	}
	put("old", 3*day)
	put("new", time.Minute)
	f.put(t, k, 1)
	require.Equal(t, []string{"new", "old"}, get())
	require.Equal(t, Kind{Open: 1}, f.Stats().Logs)

	// A shorter term works at once for an open store and for a closed one.
	f.project("org", "a", 4*day)
	require.NoError(t, f.Maintain(t.Context(), "org"))
	require.Equal(t, []string{"new", "old"}, get())
	f.project("org", "a", 2*day)
	require.NoError(t, f.Maintain(t.Context(), "org"))
	require.Equal(t, []string{"new"}, get())
	size, err := f.Size(k)
	require.NoError(t, err)
	require.Positive(t, size.Metrics)
	require.Positive(t, size.Logs)
	same, err := f.Size(Key{Org: "org"})
	require.NoError(t, err)
	require.Equal(t, size.Logs, same.Logs)

	f.pass(2 * time.Hour)
	f.CloseIdle(t.Context())
	require.Zero(t, f.Stats().Logs.Open)
	f.pass(4 * day)
	require.NoError(t, f.Maintain(t.Context(), ""))
	require.NoDirExists(t, f.path(k), "nothing is left of a silent project")

	put("again", 0)
	f.forget(k)
	require.NoError(t, f.Drop(t.Context(), k))
	require.NoDirExists(t, f.path(k))
	trash, err := os.ReadDir(filepath.Join(f.dir, "trash"))
	require.NoError(t, err)
	require.Len(t, trash, 1)
}

func TestSnapshotAndReplace(t *testing.T) {
	require.NoError(t, vlog.Setup(slog.New(slog.DiscardHandler), 0))
	f := newFixture(t)
	f.now.Store(time.Now().UnixMilli())
	k := f.project("org", "a", 7*day)
	message := func(f *fixture, k Key) (out []string) {
		ref, err := f.ReadLogs(t.Context(), k)
		require.NoError(t, err)
		defer ref.Release()
		lines, _, err := logs.NewEngine().Search(t.Context(), ref.Store, logs.Filter{From: f.time().Add(-day), To: f.time().Add(time.Minute)}, 10)
		require.NoError(t, err)
		for _, l := range lines {
			out = append(out, l.Message)
		}
		return out
	}
	say := func(text string) {
		ref, err := f.WriteLogs(t.Context(), k)
		require.NoError(t, err)
		defer ref.Release()
		require.NoError(t, ref.Write(text, []logs.Row{{Source: logs.Source{Type: logs.Container, Host: "h", Name: "c"}, Time: f.time(), Level: "info", Message: text}}))
	}
	f.put(t, k, 1)
	say("before") // not flushed: the snapshot has to do it
	dir := t.TempDir()
	first, second, short := filepath.Join(dir, "1"), filepath.Join(dir, "2"), filepath.Join(dir, "3")
	require.NoError(t, f.Snapshot(t.Context(), k, first, Parts{Logs: true}))
	f.pass(time.Minute)
	f.put(t, k, 2)
	say("after")
	f.pass(2 * time.Hour)
	f.CloseIdle(t.Context())
	require.NoError(t, f.Snapshot(t.Context(), k, second, Parts{Logs: true}), "a closed store opens for it")
	require.NoError(t, f.Snapshot(t.Context(), k, short, Parts{}))
	require.NoDirExists(t, filepath.Join(short, logsDir))
	require.NoError(t, f.Snapshot(t.Context(), Key{"org", "nope"}, filepath.Join(dir, "4"), Parts{Logs: true, Traces: true}), "nothing to copy")

	// The copies do not depend on the store and on each other.
	f.pass(-2 * time.Hour)
	for i, from := range []string{first, second} {
		g := newFixture(t)
		g.now.Store(f.now.Load())
		require.NoError(t, g.Replace(g.project("org", "b", 7*day), from))
		require.Equal(t, float64(i+1), g.get(t, Key{"org", "b"}))
		require.Equal(t, [][]string{{"before"}, {"after", "before"}}[i], message(g, Key{"org", "b"}))
	}
	require.Equal(t, 2.0, f.get(t, k))
	require.Equal(t, []string{"after", "before"}, message(f, k))
}

func TestTraces(t *testing.T) {
	require.NoError(t, vlog.Setup(slog.New(slog.DiscardHandler), 0))
	f := newFixture(t)
	f.now.Store(time.Now().UnixMilli())
	k := f.project("org", "a", 7*day)
	put := func(id string, ago time.Duration) {
		ref, err := f.WriteTraces(t.Context(), k)
		require.NoError(t, err)
		defer ref.Release()
		require.NoError(t, ref.Write([]traces.Span{{TraceID: id, SpanID: "1", Service: "api", Name: "GET", Start: f.time().Add(-ago)}}))
		ref.Flush()
	}
	has := func(f *fixture, k Key, id string) bool {
		ref, err := f.ReadTraces(t.Context(), k)
		if errors.Is(err, ErrNoData) {
			return false
		}
		require.NoError(t, err)
		defer ref.Release()
		list, _, err := traces.NewEngine().Trace(t.Context(), []*traces.Store{ref.Store}, id, f.time())
		require.NoError(t, err)
		return len(list) == 1
	}
	put("old", 5*day)
	put("new", time.Hour)
	require.True(t, has(f, k, "old"))
	copied := filepath.Join(t.TempDir(), "1")
	require.NoError(t, f.Snapshot(t.Context(), k, copied, Parts{Logs: true}))
	require.NoDirExists(t, filepath.Join(copied, tracesDir), "nobody has asked for them")
	require.NoError(t, f.Snapshot(t.Context(), k, copied, Parts{Traces: true}))
	g := newFixture(t)
	g.now.Store(f.now.Load())
	to := g.project("org", "b", 7*day)
	require.NoError(t, g.Replace(to, copied))
	require.True(t, has(g, to, "new"))

	f.project("org", "a", 2*day)
	require.NoError(t, f.Maintain(t.Context(), "org"))
	require.False(t, has(f, k, "old"))
	require.True(t, has(f, k, "new"))
	size, err := f.Size(k)
	require.NoError(t, err)
	require.Positive(t, size.Traces)
	require.Equal(t, 1, f.Stats().Traces.Open)
	require.NoError(t, f.DropTraces(t.Context()))
	require.False(t, has(f, k, "new"))
	require.NoDirExists(t, f.path(k))
}
