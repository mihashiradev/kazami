package deliver

import (
	"context"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func batch(text string) *Batch { return &Batch{ID: id.New(), Body: []byte(text), saved: func() {}} }

func drain(d *Disk, kind string) (out []string) {
	for b := d.Head(kind); b != nil; b = d.Head(kind) {
		out = append(out, string(b.Body))
		d.Done(kind, b)
	}
	return out
}

func TestDiskKeepsOrderOverRestart(t *testing.T) {
	dir := t.TempDir()
	d, err := OpenDisk(dir, 1<<20, "logs", "metrics")
	require.NoError(t, err)
	for i := range 5 {
		require.NoError(t, d.Append("metrics", batch(fmt.Sprint("m", i))))
	}
	require.NoError(t, d.Append("logs", batch("l0")))
	first := d.Head("metrics")
	require.Same(t, first, d.Head("metrics"))
	require.False(t, first.Replay)
	d.Done("metrics", first)
	d.Close()

	// What was taken from an unfinished file comes again, marked as a possible repetition.
	d, err = OpenDisk(dir, 1<<20, "logs", "metrics")
	require.NoError(t, err)
	require.True(t, d.Head("metrics").Replay)
	require.NoError(t, d.Append("metrics", batch("m5")))
	require.Equal(t, []string{"m0", "m1", "m2", "m3", "m4", "m5"}, drain(d, "metrics"))
	require.Equal(t, []string{"l0"}, drain(d, "logs"))
	size, dropped := d.Stats()
	require.Zero(t, size)
	require.Zero(t, dropped)
	left, err := filepath.Glob(filepath.Join(dir, "*", "*"))
	require.NoError(t, err)
	require.Empty(t, left)
	d.Close()
}

func TestDiskKeepsSource(t *testing.T) {
	d, err := OpenDisk(t.TempDir(), 1<<20, "metrics")
	require.NoError(t, err)
	t.Cleanup(d.Close)
	one := batch("body")
	one.Source, one.Replay = id.New(), true
	require.NoError(t, d.Append("metrics", one))
	got := d.Head("metrics")
	require.Equal(t, one.Source, got.Source)
	require.Equal(t, "body", string(got.Body))
	require.True(t, got.Replay)
	bad := batch("body")
	bad.Source = "short"
	require.Error(t, d.Append("metrics", bad))
}

func TestDiskSurvivesTornRecord(t *testing.T) {
	dir := t.TempDir()
	d, err := OpenDisk(dir, 1<<20, "logs")
	require.NoError(t, err)
	for _, text := range []string{"a", "b", "c"} {
		require.NoError(t, d.Append("logs", batch(text)))
	}
	d.Close()
	path := filepath.Join(dir, "logs", "000000000001.seg")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw[:len(raw)-1], 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", "000000000002.seg"), []byte("\xff\xff\xff\xffgarbage and nothing else but garbage"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", "notes.txt"), []byte("not ours"), 0o600))

	d, err = OpenDisk(dir, 1<<20, "logs")
	require.NoError(t, err)
	require.NoError(t, d.Append("logs", batch("d")))
	require.Equal(t, []string{"a", "b", "d"}, drain(d, "logs"))
	d.Close()
	require.FileExists(t, filepath.Join(dir, "logs", "notes.txt"))
}

func TestDiskDropsOldLogsFirst(t *testing.T) {
	const big = 1 << 20
	body := strings.Repeat("x", big)
	d, err := OpenDisk(t.TempDir(), 20<<20, "logs", "metrics")
	require.NoError(t, err)
	defer d.Close()
	for i := range 9 {
		require.NoError(t, d.Append("metrics", batch(fmt.Sprint(i, body))))
		require.NoError(t, d.Append("logs", batch(fmt.Sprint(i, body))))
	}
	taken := d.Head("logs")
	for i := range 6 {
		require.NoError(t, d.Append("metrics", batch(fmt.Sprint(9+i, body))))
	}
	d.Done("logs", taken) // it is not there any more, nothing happens
	size, dropped := d.Stats()
	require.LessOrEqual(t, size, int64(20<<20))
	require.NotZero(t, dropped)
	metrics, logs := drain(d, "metrics"), drain(d, "logs")
	require.Len(t, metrics, 15)
	require.Equal(t, 9, len(logs)+int(dropped))
	require.True(t, strings.HasPrefix(logs[len(logs)-1], "8"), "the newest stay")

	require.Error(t, d.Append("logs", batch(strings.Repeat("x", 21<<20))))
}

// fakeHub is a hub whose behavior a test changes.
type fakeHub struct {
	mu     sync.Mutex
	status int
	boot   string
	got    []string // bodies, with "*" if they are marked as repeated
	tries  int
	header http.Header
}

func (f *fakeHub) set(status int, boot string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.boot = status, boot
}

func (f *fakeHub) attempts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tries
}

func (f *fakeHub) taken() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.got
	f.got = nil
	return out
}

func (f *fakeHub) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tries++
	f.header = r.Header
	if f.status == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	rec := httptest.NewRecorder()
	rec.Header().Set(agentproto.HeaderBoot, f.boot)
	rec.WriteHeader(f.status)
	if f.status == 200 {
		mark := ""
		if r.Header.Get(agentproto.HeaderReplay) != "" {
			mark = "*"
		}
		f.got = append(f.got, string(raw)+mark)
	}
	return rec.Result(), nil
}

func newQueue(t *testing.T, disk *Disk, replay time.Duration) (*Queue, *fakeHub) {
	t.Helper()
	at, err := url.Parse("https://hub.example.com")
	require.NoError(t, err)
	hub, err := NewHub(HubOptions{URL: at, Token: "kz_ing_x", HostID: "h1"})
	require.NoError(t, err)
	fake := &fakeHub{status: 200, boot: "1"}
	hub.http.Transport = fake
	return NewQueue(Kind{Name: "metrics", Path: "/write", Encoding: "snappy", Window: 1000}, hub, disk, replay, slog.New(slog.DiscardHandler)), fake
}

func run(t *testing.T, q *Queue) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = q.Run(ctx) }()
	return func() { cancel(); <-done }
}

func TestQueueSurvivesOutage(t *testing.T) {
	disk, err := OpenDisk(t.TempDir(), 1<<20, "metrics")
	require.NoError(t, err)
	defer disk.Close()
	synctest.Test(t, func(t *testing.T) {
		q, hub := newQueue(t, disk, 0)
		defer run(t, q)()
		saved := 0
		push := func(text string) { q.Push([]byte(text), func() { saved++ }); synctest.Wait() }
		push("a")
		push("b")
		require.Equal(t, []string{"a", "b"}, hub.taken())
		require.Equal(t, 2, saved)
		require.Equal(t, "Bearer kz_ing_x", hub.header.Get("Authorization"))
		require.Equal(t, "h1", hub.header.Get(agentproto.HeaderHost))

		hub.set(0, "1")
		for i := range 120 { // half an hour
			push(fmt.Sprint(i))
			time.Sleep(15 * time.Second)
		}
		require.Equal(t, 122, saved, "everything is on the disk")
		require.Less(t, hub.attempts(), 60)
		hub.set(503, "1")
		time.Sleep(2 * time.Minute)
		require.Empty(t, hub.taken())
		hub.set(200, "1")
		time.Sleep(75 * time.Second)
		got := hub.taken()
		require.Len(t, got, 120)
		require.Equal(t, "0*", got[0], "the hub may have it")
		require.Equal(t, "1", got[1])
		require.Equal(t, "119", got[119])
		push("c")
		require.Equal(t, []string{"c"}, hub.taken())
		require.NotZero(t, q.Stats().Errors[0])
		require.NotZero(t, q.Stats().Errors[503])
	})
}

func TestQueueRepeatsAfterHubCrash(t *testing.T) {
	disk, err := OpenDisk(t.TempDir(), 1<<20, "metrics")
	require.NoError(t, err)
	defer disk.Close()
	synctest.Test(t, func(t *testing.T) {
		q, hub := newQueue(t, disk, 30*time.Second)
		defer run(t, q)()
		push := func(text string) { q.Push([]byte(text), nil); synctest.Wait() }
		for _, text := range []string{"a", "b", "c", "d"} {
			push(text)
			time.Sleep(12 * time.Second)
		}
		require.Equal(t, []string{"a", "b", "c", "d"}, hub.taken())

		// The hub is away for a long time: the window is counted from its last answer.
		hub.set(0, "")
		push("e")
		time.Sleep(time.Hour)
		hub.set(200, "2")
		time.Sleep(75 * time.Second)
		require.Equal(t, []string{"e*", "b*", "c*", "d*"}, hub.taken())

		// A break of the network is not a crash.
		hub.set(0, "")
		push("f")
		time.Sleep(time.Minute)
		hub.set(200, "2")
		time.Sleep(75 * time.Second)
		require.Equal(t, []string{"f*"}, hub.taken())

		// The window is limited by memory too.
		push(strings.Repeat("x", 900))
		push(strings.Repeat("y", 900))
		hub.taken()
		hub.set(200, "3")
		time.Sleep(time.Second)
		push("g")
		got := hub.taken()
		require.Len(t, got, 2)
		require.Equal(t, "g", got[0])
		require.True(t, strings.HasPrefix(got[1], "y"))
	})
}

func TestQueueRefusals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q, hub := newQueue(t, nil, 0) // no disk at all
		unknown := 0
		q.Unknown = func() { unknown++ }
		defer run(t, q)()

		hub.set(400, "1")
		q.Push([]byte("bad"), nil)
		synctest.Wait()
		require.Equal(t, 1, hub.attempts(), "it is not repeated")
		require.Contains(t, q.Stats().Rejected, "400")

		hub.set(409, "1")
		q.Push([]byte("a"), nil)
		synctest.Wait()
		require.Equal(t, 1, unknown)
		hub.set(200, "1")
		time.Sleep(3 * time.Second)
		require.Equal(t, []string{"a*"}, hub.taken())

		// A revoked key: the data waits, and the hub is not bothered.
		hub.set(401, "1")
		tries := hub.attempts()
		q.Push([]byte("b"), nil)
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		require.InDelta(t, 10, hub.attempts()-tries, 3)
		for range 100 {
			q.Push(make([]byte, 100<<10), nil)
		}
		require.NotZero(t, q.Stats().Dropped)
		require.LessOrEqual(t, q.bytes, maxMemoryOnly)
	})
}

func TestQueueKeepsDataOnStop(t *testing.T) {
	dir := t.TempDir()
	disk, err := OpenDisk(dir, 1<<20, "metrics")
	require.NoError(t, err)
	q, hub := newQueue(t, disk, 0)
	q.failing = false
	for range 3 {
		q.Push([]byte("a"), nil)
	}
	hub.set(0, "")
	stop := run(t, q)
	require.Eventually(t, func() bool { hub.mu.Lock(); defer hub.mu.Unlock(); return hub.tries > 0 }, 5*time.Second, time.Millisecond)
	stop()
	disk.Close()
	disk, err = OpenDisk(dir, 1<<20, "metrics")
	require.NoError(t, err)
	defer disk.Close()
	require.Len(t, drain(disk, "metrics"), 3)
}

func TestHubOverTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "https://other.example.com", http.StatusMovedPermanently)
			return
		}
		w.Header().Set("Retry-After", "7")
		http.Error(w, "later", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	at, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	hub, err := NewHub(HubOptions{URL: at})
	require.NoError(t, err)
	_, err = hub.Post(t.Context(), "/x", "snappy", nil)
	require.ErrorContains(t, err, "certificate")

	file := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(file, pemOf(srv), 0o600))
	pin := agentproto.Pin(srv.Certificate().RawSubjectPublicKeyInfo)
	require.True(t, agentproto.ValidPin(pin))
	elsewhere := &url.URL{Scheme: "https", Host: "192.0.2.1"} // nobody answers there
	for _, o := range []HubOptions{{URL: at, Insecure: true}, {URL: at, CAFile: file}, {URL: at, Pin: pin}, {URL: elsewhere, Pin: pin, Connect: at.Host}} {
		hub, err = NewHub(o)
		require.NoError(t, err)
		_, err = hub.Post(t.Context(), "/x", "snappy", nil)
		require.Equal(t, 503, StatusOf(err))
		var p Pause
		require.InDelta(t, 7, p.After(err).Seconds(), 1.5)
		_, err = hub.Post(t.Context(), "/moved", "snappy", nil)
		require.ErrorContains(t, err, "https://other.example.com")
		require.True(t, refused(StatusOf(err)))
	}
	hub, err = NewHub(HubOptions{URL: at, Pin: agentproto.Pin([]byte("another key"))})
	require.NoError(t, err)
	_, err = hub.Post(t.Context(), "/x", "snappy", nil)
	require.ErrorContains(t, err, "KAZAMI_HUB_PIN")

	require.NoError(t, os.WriteFile(file, []byte("nothing"), 0o600))
	_, err = NewHub(HubOptions{URL: at, CAFile: file})
	require.Error(t, err)
}

func pemOf(srv *httptest.Server) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
}

func TestStatusText(t *testing.T) {
	raw := protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), 3)
	raw = protowire.AppendString(protowire.AppendTag(raw, 2, protowire.BytesType), "the key is wrong")
	require.Equal(t, "the key is wrong", string(statusText(raw)))
	require.Empty(t, statusText(raw[:5]))
	require.Empty(t, statusText(nil))
}
