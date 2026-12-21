//go:build integration

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/internal/platform/dockertest"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const linuxImage = "debian:stable-slim"

// listenHost is an address that containers can reach. Docker Desktop reaches the loopback
// address of the machine, plain Docker does not.
func listenHost() string {
	if runtime.GOOS == "linux" {
		return "0.0.0.0"
	}
	return "127.0.0.1"
}

func buildAgent(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "kazami-agent")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, "../kazami-agent")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux")
	text, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", text)
	return out
}

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
	require.NoError(t, err, "%s", out)
	return string(out)
}

// startAgent runs the agent as the UI tells to do it.
func startAgent(t *testing.T, binary, hub, key, host string) (container string) {
	t.Helper()
	container = "kazami-test-" + id.New() // of the container and of its volume
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "logs", container).CombinedOutput()
			t.Logf("%s", out)
		}
		_ = exec.Command("docker", "rm", "-f", container).Run()
		_ = exec.Command("docker", "volume", "rm", container).Run()
	})
	docker(t, "run", "-d", "--name", container,
		"--pid", "host", "--network", "host", "--read-only", "--cap-drop", "ALL", "--cap-add", "DAC_READ_SEARCH", addHost, "--label", "kazami.logs=false",
		"-v", "/:/host:ro", "-v", "/var/run/docker.sock:/var/run/docker.sock:ro", "-v", container+":/var/lib/kazami-agent", "-v", binary+":/kazami-agent:ro",
		"-e", "KAZAMI_HUB="+hub, "-e", "KAZAMI_TOKEN="+key, "-e", "KAZAMI_HOSTNAME="+host, linuxImage, "/kazami-agent")
	return container
}

// The agent shows a host with its containers, and a crash of the hub makes no hole in the graphs.
func TestAgentWithHub(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	hub := startProcess(t, data, listenHost())
	hub.setUp()
	port := hub.port("http")
	project := hub.api("POST", "/orgs/acme/projects", map[string]any{"name": "Shop", "tint": "blue"})["id"]
	key := hub.api("POST", "/orgs/acme/ingest-keys", map[string]any{"kind": "agent", "name": "web-01", "project": project})
	limited := dockertest.Start(t, linuxImage, []string{"--memory", "64m"}, "sleep", "600")
	started := time.Now()
	startAgent(t, buildAgent(t), "http://"+hostName+":"+port, key["token"].(string), "web-01")

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		seen := hub.api("GET", "/orgs/acme/ingest-keys/"+key["id"].(string)+"/first-seen", nil)
		assert.Equal(c, "web-01", seen["host"])
		assert.NotNil(c, seen["metricsAt"])
	}, 60*time.Second, 200*time.Millisecond)
	t.Logf("the host is online after %s", time.Since(started).Round(time.Millisecond))

	name := docker(t, "inspect", "-f", "{{slice .Name 1}}", limited)
	name = name[:len(name)-1]
	require.Equal(t, 1.0, hub.query(`container_up{host="web-01",project="shop"}`, "container")[name])
	require.Equal(t, float64(64<<20), hub.query("container_memory_limit_bytes", "container")[name])
	for _, metric := range []string{"host_memory_total_bytes", "host_cpu_usage_percent", "host_load1", "host_uptime_seconds"} {
		require.Contains(t, hub.query(metric, "host"), "web-01", metric)
	}

	// A container that fails tells why, in the list and in its history, also after its removal.
	failed := "kazami-test-" + id.New()
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", failed).Run() })
	docker(t, "run", "-d", "--name", failed, linuxImage, "sh", "-c", "echo starting; echo no database >&2; sleep 6; exit 3")
	page := "/orgs/acme/hosts/web-01/containers/" + failed
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		list := hub.api("GET", "/orgs/acme/containers?host=web-01", nil)["items"].([]any)
		for _, item := range list {
			if box := item.(map[string]any); box["name"] == failed {
				assert.Equal(c, "exited", box["state"])
				assert.Equal(c, 3.0, box["exitCode"])
				assert.Equal(c, "no database", box["lastLine"])
				return
			}
		}
		assert.Fail(c, "not in the list")
	}, 30*time.Second, 200*time.Millisecond)
	docker(t, "rm", failed)
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.NotNil(c, hub.api("GET", page, nil)["removedAt"])
		var kinds []string
		for _, e := range hub.api("GET", page+"/events", nil)["items"].([]any) {
			kinds = append(kinds, e.(map[string]any)["kind"].(string))
		}
		assert.Equal(c, []string{"remove", "die", "create"}, kinds)
	}, 15*time.Second, 200*time.Millisecond)

	time.Sleep(10 * time.Second)
	hub.kill()
	time.Sleep(20 * time.Second)
	hub = startProcessAt(t, data, listenHost(), port)
	hub.signIn()
	// The points are 15 seconds apart. The hub was away for 20.
	want := time.Since(started).Seconds()/15 - 1
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.GreaterOrEqual(c, hub.query("count_over_time(host_load1[10m])", "host")["web-01"], want)
		hole := hub.query("max_over_time((time() - timestamp(host_load1))[2m:1s])", "host")["web-01"]
		assert.LessOrEqual(c, hole, 16.5, "two points in a row are too far from each other")
	}, 75*time.Second, 500*time.Millisecond)
}

func TestSilentAgentGoesOffline(t *testing.T) {
	t.Parallel()
	hub := startProcess(t, t.TempDir(), listenHost())
	hub.setUp()
	key := hub.api("POST", "/orgs/acme/ingest-keys", map[string]any{"kind": "agent", "name": "web-01", "project": nil})
	agent := startAgent(t, buildAgent(t), "http://"+hostName+":"+hub.port("http"), key["token"].(string), "web-01")
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		list := hub.api("GET", "/orgs/acme/hosts", nil)["items"].([]any)
		if assert.Len(c, list, 1) {
			assert.Equal(c, true, list[0].(map[string]any)["online"])
		}
	}, 60*time.Second, 200*time.Millisecond)

	docker(t, "stop", "-t", "5", agent)
	silent := time.Now()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.Equal(c, false, hub.api("GET", "/orgs/acme/hosts/web-01", nil)["online"])
	}, 110*time.Second, 200*time.Millisecond)
	t.Logf("the host is offline after %s", time.Since(silent).Round(time.Millisecond))
	require.InDelta(t, 90, time.Since(silent).Seconds(), 10)
}

// logHub is a hub that stores logs, loses the last of them in a crash and drops repeated batches.
type logHub struct {
	t *testing.T

	mu    sync.Mutex
	down  bool
	boot  string
	kept  map[string][]int // by batch
	times map[string]time.Time
	twice int
}

var numbered = regexp.MustCompile(`^line (\d+)$`)

func (h *logHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.down || err != nil {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set(agentproto.HeaderBoot, h.boot)
	switch r.URL.Path {
	case agentproto.PathReport:
		out, err := proto.Marshal(&agentproto.ReportResponse{Config: &agentproto.AgentConfig{Logs: &agentproto.LogConfig{Containers: true, LinesPerSecond: 2000}}})
		assert.NoError(h.t, err)
		_, _ = w.Write(out)
	case agentproto.PathLogs:
		z, err := zstd.NewReader(nil)
		assert.NoError(h.t, err)
		defer z.Close()
		raw, err = z.DecodeAll(raw, nil)
		assert.NoError(h.t, err)
		req := plogotlp.NewExportRequest()
		assert.NoError(h.t, req.UnmarshalProto(raw))
		batch := r.Header.Get(agentproto.HeaderBatch)
		if h.kept[batch] != nil {
			assert.Equal(h.t, "1", r.Header.Get(agentproto.HeaderReplay), "a repeated batch must be marked")
			h.twice++
			return
		}
		lines := []int{}
		for _, res := range req.Logs().ResourceLogs().All() {
			for _, l := range res.ScopeLogs().At(0).LogRecords().All() {
				if m := numbered.FindStringSubmatch(l.Body().Str()); m != nil {
					n, _ := strconv.Atoi(m[1])
					lines = append(lines, n)
				}
			}
		}
		h.kept[batch], h.times[batch] = lines, time.Now()
	}
}

// crash loses what came in the last seconds, as the storage of logs does.
func (h *logHub) crash() (lost int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.down = true
	for batch, at := range h.times {
		if time.Since(at) < 8*time.Second {
			lost += len(h.kept[batch])
			delete(h.kept, batch)
			delete(h.times, batch)
		}
	}
	return lost
}

func (h *logHub) up(boot string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.down, h.boot = false, boot
}

func (h *logHub) lines() (seen map[int]int, last int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	seen = map[int]int{}
	for _, lines := range h.kept {
		for _, n := range lines {
			seen[n]++
			last = max(last, n)
		}
	}
	return seen, last
}

func TestNoLineOfLogIsLost(t *testing.T) {
	h := &logHub{t: t, boot: "1", kept: map[string][]int{}, times: map[string]time.Time{}}
	ln, err := net.Listen("tcp", listenHost()+":0")
	require.NoError(t, err)
	srv := &http.Server{Handler: h, ReadHeaderTimeout: time.Minute}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	_, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)

	agent := startAgent(t, buildAgent(t), "http://"+net.JoinHostPort(hostName, port), "kz_ing_test", "web-01")
	time.Sleep(3 * time.Second)
	const total = 12_000 // half a minute
	writer := dockertest.Start(t, linuxImage, nil, "bash", "-c", fmt.Sprintf(
		`for ((i = 1; i <= %d; i++)); do echo "line $i"; ((i %% 40)) || sleep 0.1; done; sleep 600`, total))
	require.NotEmpty(t, writer)

	time.Sleep(6 * time.Second)
	lost := h.crash()
	time.Sleep(4 * time.Second)
	h.up("2")
	time.Sleep(6 * time.Second)
	docker(t, "kill", "-s", "KILL", agent)
	time.Sleep(2 * time.Second)
	docker(t, "start", agent)

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		_, last := h.lines()
		assert.Equal(c, total, last)
	}, 60*time.Second, 200*time.Millisecond)
	time.Sleep(2 * time.Second)
	seen, _ := h.lines()
	missing, repeated := 0, 0
	for i := 1; i <= total; i++ {
		switch {
		case seen[i] == 0:
			missing++
		case seen[i] > 1:
			repeated++
		}
	}
	t.Logf("the hub lost %d lines in the crash, %d batches came twice, %d lines were read twice after the crash of the agent", lost, h.twice, repeated)
	require.NotZero(t, lost)
	require.Zero(t, missing)
	// After its own crash the agent reads again from the last saved position, 5 seconds at most.
	require.Less(t, repeated, 6*400)
}

// Logs come to the hub once and without holes, also when the hub is killed.
func TestLogsSurviveCrashOfHub(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	hub := startProcess(t, data, listenHost())
	hub.setUp()
	port := hub.port("http")
	key := hub.api("POST", "/orgs/acme/ingest-keys", map[string]any{"kind": "agent", "name": "web-01", "project": nil})
	startAgent(t, buildAgent(t), "http://"+hostName+":"+port, key["token"].(string), "web-01")
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.Len(c, hub.api("GET", "/orgs/acme/hosts", nil)["items"], 1)
	}, 60*time.Second, 200*time.Millisecond)
	time.Sleep(6 * time.Second) // the agent begins with what is written from now on

	const total = 10_000 // half a minute
	writer := "kazami-test-" + id.New()
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", writer).Run() })
	started := time.Now()
	docker(t, "run", "-d", "--name", writer, linuxImage, "bash", "-c", fmt.Sprintf(
		`for ((i = 1; i <= %d; i++)); do echo "line $i"; ((i %% 40)) || sleep 0.1; done; echo "ERROR the end"`, total))
	lines := func() (seen map[string]int) {
		seen = map[string]int{}
		q := map[string]any{"name": []string{writer}, "from": started.Add(-time.Minute), "to": time.Now().Add(time.Minute), "limit": 1000}
		for q["to"] != nil {
			page := hub.api("POST", "/orgs/acme/logs/search", q)
			for _, l := range page["lines"].([]any) {
				seen[l.(map[string]any)["message"].(string)]++
			}
			q["to"] = page["next"]
		}
		return seen
	}
	time.Sleep(16 * time.Second)
	hub.kill()
	time.Sleep(3 * time.Second)
	hub = startProcessAt(t, data, listenHost(), port)
	hub.signIn()
	kept := len(lines())
	t.Logf("%d lines were on the disk after the crash", kept)
	require.NotZero(t, kept)

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		found := hub.api("POST", "/orgs/acme/logs/facets", map[string]any{"name": []string{writer}, "query": "error", "from": started, "to": time.Now().Add(time.Minute)})
		assert.EqualValues(c, 1, found["lines"])
	}, 90*time.Second, 500*time.Millisecond)
	time.Sleep(5 * time.Second)
	seen := lines()
	for i := 1; i <= total; i++ {
		require.Equal(t, 1, seen[fmt.Sprint("line ", i)], "line %d", i)
	}
	require.Len(t, seen, total+1)
}
