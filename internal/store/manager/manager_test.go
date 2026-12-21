package manager

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/metrics"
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
		Retention: func(_ context.Context, k Key) (time.Duration, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if d, ok := f.keep[k]; ok {
				return d, nil
			}
			return 0, ErrUnknown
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
	require.Equal(t, Stats{Open: 1, Series: 1}, f.Stats())
	size, err := f.Size(k)
	require.NoError(t, err)
	require.Positive(t, size)
}

func TestIdleStoresClose(t *testing.T) {
	f := newFixture(t)
	a, b := f.project("org", "a", 7*day), f.project("org", "b", 7*day)
	f.put(t, a, 1)
	f.put(t, b, 2)
	f.pass(59 * time.Minute)
	f.CloseIdle(t.Context())
	require.Equal(t, 2, f.Stats().Open)

	f.pass(2 * time.Minute)
	require.Equal(t, 2.0, f.get(t, b)) // somebody is looking at this one
	held, err := f.Read(t.Context(), a)
	require.NoError(t, err)
	f.pass(11 * time.Minute)
	f.CloseIdle(t.Context())
	require.Equal(t, 1, f.Stats().Open, "a store in use stays open")
	held.Release()
	held.Release() // harmless
	f.CloseIdle(t.Context())
	require.Equal(t, 0, f.Stats().Open)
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
	require.Zero(t, f.Stats().Open, "the round does not leave stores open")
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
	require.EqualValues(t, 1, f.Stats().Errors, "not opened again at once")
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
			require.NoError(t, f.shut(t.Context(), k, nil, nil))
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
