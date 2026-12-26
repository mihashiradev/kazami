package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/klauspost/compress/zstd"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/agent/config"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// world is a hub and a Docker engine that a test controls.
type world struct {
	t *testing.T

	mu       sync.Mutex
	status   int
	config   *agentproto.AgentConfig
	reports  []*agentproto.Report
	series   map[string]float64
	lines    []string
	batches  map[string]bool // of logs, by id
	state    string          // of the only container
	events   chan string
	logLines chan string

	orders chan *agentproto.Action       // what the hub wants
	done   chan *agentproto.ActionResult // what the agent has answered
	acts   []string                      // requests to change something in Docker
	polls  int
}

func unzip(t *testing.T, r *http.Request) []byte {
	raw, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	if r.Header.Get("Content-Encoding") == "snappy" {
		raw, err = snappy.Decode(nil, raw)
	} else {
		z, zerr := zstd.NewReader(nil)
		require.NoError(t, zerr)
		defer z.Close()
		raw, err = z.DecodeAll(raw, nil)
	}
	require.NoError(t, err)
	return raw
}

// actions answers the questions of the agent about containers.
func (w *world) actions(rw http.ResponseWriter, r *http.Request) {
	in := &agentproto.ActionPoll{}
	require.NoError(w.t, proto.Unmarshal(unzip(w.t, r), in))
	w.mu.Lock()
	w.polls++
	w.mu.Unlock()
	if in.GetDone() != nil {
		w.done <- in.GetDone()
		return
	}
	select {
	case <-r.Context().Done():
	case one := <-w.orders:
		out, err := proto.Marshal(&agentproto.ActionOrders{Actions: []*agentproto.Action{one}})
		require.NoError(w.t, err)
		_, _ = rw.Write(out)
	}
}

func (w *world) hub(rw http.ResponseWriter, r *http.Request) {
	if r.URL.Path == agentproto.PathActions {
		w.actions(rw, r)
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	rw.Header().Set(agentproto.HeaderBoot, "boot")
	if w.status != 0 {
		http.Error(rw, "no", w.status)
		return
	}
	raw := unzip(w.t, r)
	switch r.URL.Path {
	case agentproto.PathReport:
		in := &agentproto.Report{}
		require.NoError(w.t, proto.Unmarshal(raw, in))
		w.reports = append(w.reports, in)
		out, err := proto.Marshal(&agentproto.ReportResponse{Host: in.GetHostname(), Config: w.config, Warnings: []string{"careful"}})
		require.NoError(w.t, err)
		_, _ = rw.Write(out)
	case agentproto.PathMetrics:
		var in prompb.WriteRequest
		require.NoError(w.t, in.Unmarshal(raw))
		for _, s := range in.Timeseries {
			name := s.Labels[0].Value
			for _, l := range s.Labels {
				if l.Name == "container" {
					name += "/" + l.Value
				}
			}
			w.series[name] = s.Samples[0].Value
		}
	case agentproto.PathLogs:
		// A stop may cut a request that has arrived already. The agent sends it again and says so, and the hub
		// drops what it has.
		batch := r.Header.Get(agentproto.HeaderBatch)
		if w.batches[batch] && r.Header.Get(agentproto.HeaderReplay) == "1" {
			return
		}
		w.batches[batch] = true
		req := plogotlp.NewExportRequest()
		require.NoError(w.t, req.UnmarshalProto(raw))
		for _, res := range req.Logs().ResourceLogs().All() {
			name, _ := res.Resource().Attributes().Get("container.name")
			for _, l := range res.ScopeLogs().At(0).LogRecords().All() {
				w.lines = append(w.lines, name.Str()+": "+l.Body().Str())
			}
		}
	default:
		w.t.Errorf("unknown path %s", r.URL.Path)
	}
}

func (w *world) engine(rw http.ResponseWriter, r *http.Request) {
	w.mu.Lock()
	state := w.state
	w.mu.Unlock()
	if r.Method != http.MethodGet {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.acts = append(w.acts, r.URL.Path)
		rw.WriteHeader(http.StatusNoContent)
		return
	}
	flush := http.NewResponseController(rw).Flush
	switch r.URL.Path {
	case "/version":
		_, _ = io.WriteString(rw, `{"Version":"29.1.0"}`)
	case "/containers/json":
		_, _ = fmt.Fprintf(rw, `[{"Id":"abc","Names":["/api"],"Image":"api:1","State":%q,"Labels":{"com.docker.compose.project":"shop"}},{"Id":"def","Names":["/quiet"],"Image":"q","State":"running","Labels":{"kazami.logs":"false","kazami.actions":"false"}}]`, state)
	case "/containers/abc/json", "/containers/def/json":
		_, _ = fmt.Fprintf(rw, `{"RestartCount":2,"State":{"StartedAt":"2026-01-02T03:04:05Z","FinishedAt":"2026-01-02T03:04:09Z","ExitCode":3},"HostConfig":{"Memory":1000}}`)
	case "/containers/abc/stats", "/containers/def/stats":
		_, _ = fmt.Fprintf(rw, `{"read":%q,"cpu_stats":{"cpu_usage":{"total_usage":%d}},"memory_stats":{"usage":100,"limit":1000}}`, time.Now().Format(time.RFC3339Nano), time.Now().UnixNano()/2)
	case "/events":
		_ = flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case e := <-w.events:
				_ = json.NewEncoder(rw).Encode(map[string]any{"Action": e, "Actor": map[string]string{"ID": "abc"}})
				_ = flush()
			}
		}
	case "/containers/abc/logs":
		if r.URL.Query().Get("follow") == "" {
			text := "2026-01-02T03:04:09Z \x1b[31mboom\x1b[0m\n"
			_, _ = rw.Write(append([]byte{2, 0, 0, 0, 0, 0, 0, byte(len(text))}, text...))
			return
		}
		_ = flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case l := <-w.logLines:
				text := time.Now().Format(time.RFC3339Nano) + " " + l + "\n"
				_, _ = rw.Write(append([]byte{1, 0, 0, 0, 0, 0, 0, byte(len(text))}, text...))
				_ = flush()
			}
		}
	default:
		w.t.Errorf("unexpected call %s", r.URL)
	}
}

func (w *world) eventually(what string, ok func() bool) {
	w.t.Helper()
	require.Eventually(w.t, func() bool { w.mu.Lock(); defer w.mu.Unlock(); return ok() }, 20*time.Second, 20*time.Millisecond, what)
}

func (w *world) last() *agentproto.Report {
	if len(w.reports) == 0 {
		return &agentproto.Report{}
	}
	return w.reports[len(w.reports)-1]
}

func start(t *testing.T) (*world, config.Config, func() func() error) {
	t.Helper()
	w := &world{
		t: t, state: "running", series: map[string]float64{}, batches: map[string]bool{}, events: make(chan string, 10), logLines: make(chan string, 10),
		orders: make(chan *agentproto.Action), done: make(chan *agentproto.ActionResult, 1),
		config: &agentproto.AgentConfig{MetricsIntervalS: 5, ReportIntervalS: 5, Logs: &agentproto.LogConfig{Containers: true}},
	}
	hub := httptest.NewServer(http.HandlerFunc(w.hub))
	t.Cleanup(hub.Close)
	dir, err := os.MkdirTemp("", "kz")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", socket)
	require.NoError(t, err)
	engine := &httptest.Server{Listener: ln, Config: &http.Server{Handler: http.HandlerFunc(w.engine)}}
	engine.Start()
	t.Cleanup(func() { engine.CloseClientConnections(); engine.Close() })
	at, err := url.Parse(hub.URL)
	require.NoError(t, err)
	conf := config.Config{
		Hub: at, Token: "kz_ing_x", Hostname: "web", Tags: []string{"a"}, Project: "shop", Replay: 30 * time.Second, BufferBytes: 1 << 20,
		DockerSocket: socket, HostRoot: "hoststat/testdata/debian13", StateDir: t.TempDir(),
	}
	return w, conf, runner(t, conf)
}

func runner(t *testing.T, conf config.Config) func() func() error {
	return func() func() error {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- Run(ctx, conf, slog.New(slog.DiscardHandler)) }()
		return func() error { cancel(); return <-done }
	}
}

func TestAgent(t *testing.T) {
	w, conf, run := start(t)
	stop := run()
	w.eventually("a report with containers", func() bool { return len(w.last().GetContainers()) == 2 })
	w.mu.Lock()
	r := w.last()
	w.mu.Unlock()
	require.Equal(t, "web", r.GetHostname())
	require.Equal(t, "29.1.0", r.GetFacts().GetDockerVersion())
	require.Equal(t, "api", r.GetContainers()[0].GetName())
	require.Equal(t, "shop", r.GetContainers()[0].GetComposeProject())
	require.EqualValues(t, 1000, r.GetContainers()[0].GetMemoryLimitBytes())
	require.Empty(t, r.GetContainers()[0].GetHealth())

	w.eventually("metrics", func() bool {
		return w.series["host_memory_total_bytes"] > 0 && w.series["container_up/api"] == 1 && w.series["container_memory_rss_bytes/quiet"] == 100 && w.series["kazami_agent_info"] == 1
	})
	w.logLines <- "hello"
	w.eventually("a line of the log", func() bool { return strings.Contains(strings.Join(w.lines, "\n"), "api: hello") })
	w.eventually("CPU of a container", func() bool { v := w.series["container_cpu_usage_percent/api"]; return v > 40 && v < 60 })

	// A change is reported at once.
	w.mu.Lock()
	w.state = "exited"
	w.mu.Unlock()
	changed := time.Now()
	w.events <- "die"
	w.eventually("the new state", func() bool {
		return len(w.last().GetContainers()) == 2 && w.last().GetContainers()[0].GetState() == "exited"
	})
	require.Less(t, time.Since(changed), 4*time.Second)
	w.mu.Lock()
	require.Equal(t, "boom", w.last().GetContainers()[0].GetLastLine())
	require.False(t, w.last().GetContainers()[0].GetStopped())
	w.mu.Unlock()
	w.events <- "stop"
	w.eventually("it was stopped", func() bool {
		return w.last().GetContainers()[0].GetStopped() && w.last().GetContainers()[0].GetLastLine() == ""
	})
	require.NoError(t, stop())

	// The id is the same after a restart, even when the state is lost.
	id := r.GetHostId()
	w.mu.Lock()
	w.reports = nil
	w.mu.Unlock()
	stop = run()
	w.eventually("a report", func() bool { return w.last().GetHostId() == id })
	require.NoError(t, stop())
	require.FileExists(t, filepath.Join(conf.StateDir, "host-id"))
}

func TestActions(t *testing.T) {
	w, conf, _ := start(t)
	conf.Actions = true
	stop := runner(t, conf)()
	w.eventually("a report with containers", func() bool { return len(w.last().GetContainers()) == 2 && w.last().GetAgent().GetActions() })
	ask := func(id, kind string) string {
		w.orders <- &agentproto.Action{Id: "o1", ContainerId: id, Kind: kind}
		done := <-w.done
		require.Equal(t, "o1", done.GetId())
		return done.GetError()
	}
	require.Empty(t, ask("abc", "restart"))
	require.Empty(t, ask("abc", "stop"))
	require.Contains(t, ask("abc", "exec"), "unknown action")
	require.Contains(t, ask("nope", "stop"), "no such container")
	require.Contains(t, ask("def", "stop"), "kazami.actions=false")
	require.NoError(t, stop())
	require.Equal(t, []string{"/containers/abc/restart", "/containers/abc/stop"}, w.acts)
}

// The hub names files, the agent follows them if the owner of the machine lets it.
func TestLogFiles(t *testing.T) {
	w, conf, _ := start(t)
	conf.HostRoot = t.TempDir()
	require.NoError(t, os.CopyFS(conf.HostRoot, os.DirFS("hoststat/testdata/debian13")))
	path := filepath.Join(conf.HostRoot, "var", "log", "shop", "app.log")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("an old line\n"), 0o600))
	w.config.Logs = &agentproto.LogConfig{Files: []*agentproto.LogFiles{{Path: "/var/log/shop/*.log", Name: "shop"}}}
	stop := runner(t, conf)()
	w.eventually("nothing is read without a folder", func() bool { return len(w.reports) >= 2 })
	require.NoError(t, stop())
	w.mu.Lock()
	require.Equal(t, agentproto.LogFilesOff, w.last().GetAgent().GetLogFiles())
	w.reports = nil
	w.mu.Unlock()

	conf.LogFolders = []string{"/var/log"}
	stop = runner(t, conf)()
	w.eventually("the state of the mask", func() bool {
		list := w.last().GetLogFiles()
		return len(list) == 1 && list[0].GetFiles() == 1 && list[0].GetCode() == "" && slices.Equal(w.last().GetAgent().GetFoundLogs(), []string{"/var/log/shop/app.log"})
	})
	write := func(line string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		require.NoError(t, err)
		_, err = f.WriteString(line + "\n")
		require.NoError(t, errors.Join(err, f.Close()))
	}
	write("a new line")
	w.eventually("a line of the file", func() bool { return slices.Equal(w.lines, []string{": a new line"}) })

	// The last lines before a stop are sent at the stop, they do not come again after it.
	for _, line := range []string{"one", "two", "three"} {
		write(line)
		time.Sleep(400 * time.Millisecond)
	}
	require.NoError(t, stop())
	stop = runner(t, conf)()
	write("after the stop")
	w.eventually("a line after the stop", func() bool { return slices.Contains(w.lines, ": after the stop") })
	require.NoError(t, stop())
	require.Equal(t, []string{": a new line", ": one", ": two", ": three", ": after the stop"}, w.lines)
}

// The hub names a program, the agent reads it, sends its metrics and tells how it went.
func TestScrapes(t *testing.T) {
	program := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = rw.Write([]byte("shop_orders 7\n"))
	}))
	t.Cleanup(program.Close)
	w, conf, _ := start(t)
	w.config.Scrapes = []*agentproto.ScrapeTarget{{Id: "01ARZ3NDEKTSV4RRFFQ69G5FAV", Name: "orders", Url: program.URL + "/metrics", IntervalS: 15, TimeoutS: 5}}
	stop := runner(t, conf)()
	w.eventually("nothing is read by default", func() bool { return len(w.reports) >= 2 })
	require.NoError(t, stop())
	w.mu.Lock()
	require.Equal(t, agentproto.ScrapeOff, w.last().GetAgent().GetScrape())
	require.NotContains(t, w.series, "shop_orders")
	w.reports = nil
	w.mu.Unlock()

	conf.Scrape = true
	stop = runner(t, conf)()
	w.eventually("metrics of the program", func() bool { return w.series["shop_orders"] == 7 && w.series["up"] == 1 })
	w.eventually("how it went", func() bool {
		list := w.last().GetScrapes()
		return len(list) == 1 && list[0].GetCode() == "" && list[0].GetSamples() == 1
	})
	require.NoError(t, stop())
}

// Without the permission on the machine the agent does not even ask, whatever the hub wants.
func TestNoActionsWithoutPermission(t *testing.T) {
	w, _, run := start(t)
	stop := run()
	w.eventually("two reports", func() bool { return len(w.reports) >= 2 && len(w.last().GetContainers()) == 2 })
	select {
	case w.orders <- &agentproto.Action{Id: "o1", ContainerId: "abc", Kind: "stop"}:
		t.Fatal("the agent has taken an order")
	case <-time.After(500 * time.Millisecond):
	}
	require.NoError(t, stop())
	require.False(t, w.last().GetAgent().GetActions())
	require.Zero(t, w.polls)
	require.Empty(t, w.acts)
}

func TestAgentOfRemovedHost(t *testing.T) {
	w, conf, _ := start(t)
	w.status = http.StatusGone
	require.ErrorIs(t, Run(t.Context(), conf, slog.New(slog.DiscardHandler)), ErrRemoved)
}

func TestHostID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "id")
	first, err := hostID(path, "m1", "web")
	require.NoError(t, err)
	again, err := hostID(path, "m1", "renamed")
	require.NoError(t, err)
	require.Equal(t, first, again)
	lost, err := hostID(path+"2", "m1", "web")
	require.NoError(t, err)
	require.Equal(t, first, lost, "a lost file does not make a new host")
	copied, err := hostID(path, "m2", "web")
	require.NoError(t, err)
	require.NotEqual(t, first, copied, "a copy of the disk is another machine")

	// Without a machine id only the file helps.
	one, err := hostID(path+"3", "", "web")
	require.NoError(t, err)
	two, err := hostID(path+"3", "", "web")
	require.NoError(t, err)
	require.Equal(t, one, two)
	id, err := hostID(filepath.Join(path, "x", "y"), "m1", "web")
	require.Error(t, err)
	require.Equal(t, first, id, "the agent works without a place for its state")
}
