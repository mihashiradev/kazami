package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
)

// The tests here run the hub as a separate process: the test binary starts itself as a hub.
const envRunAsHub = "KAZAMI_TEST_RUN_AS_HUB"

func TestMain(m *testing.M) {
	if os.Getenv(envRunAsHub) != "" {
		main()
	}
	os.Exit(m.Run())
}

// process is a running hub and a browser signed in to it.
type process struct {
	t      testing.TB
	cmd    *exec.Cmd
	listen map[string]string // listener → address
	code   string            // setup code, empty on a configured hub
	http   *http.Client
	csrf   string
}

func startProcess(t testing.TB, dataDir, host string) *process {
	t.Helper()
	return startProcessAt(t, dataDir, host, "0")
}

// startProcessAt starts the hub on a known port, so that programs find it after a restart.
func startProcessAt(t testing.TB, dataDir, host, port string) *process {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	exe, err := os.Executable()
	require.NoError(t, err)
	p := &process{t: t, http: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
	p.cmd = exec.Command(exe, "--data-dir", dataDir, "--http-addr", host+":"+port, "--otlp-http-addr", host+":0", "--otlp-grpc-addr", host+":0") //nolint:noctx // killed in Cleanup
	p.cmd.Env = append(os.Environ(), envRunAsHub+"=1")
	for _, name := range []string{"KAZAMI_SECRET_KEY", "KAZAMI_PUBLIC_URL"} {
		p.cmd.Env = append(p.cmd.Env, name+"="+testEnv(name))
	}
	stdout, err := p.cmd.StdoutPipe()
	require.NoError(t, err)
	p.cmd.Stderr = os.Stderr
	require.NoError(t, p.cmd.Start())
	t.Cleanup(p.kill)

	ready := make(chan struct{})
	go func() {
		defer close(ready)
		lines := bufio.NewScanner(stdout)
		for lines.Scan() {
			var line struct {
				Msg    string            `json:"msg"`
				Listen map[string]string `json:"listen"`
			}
			_ = json.Unmarshal(lines.Bytes(), &line)
			if _, rest, ok := strings.Cut(line.Msg, "setup code: "); ok {
				p.code, _, _ = strings.Cut(rest, " ")
			}
			if line.Listen != nil {
				p.listen = line.Listen
				go func() { _, _ = io.Copy(io.Discard, stdout) }()
				return
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(30 * time.Second):
	}
	require.NotEmpty(t, p.listen, "hub did not start")
	return p
}

// kill is kill -9: the hub has no chance to finish anything.
func (p *process) kill() {
	_ = p.cmd.Process.Kill()
	_ = p.cmd.Wait()
}

// port returns the port of a listener.
func (p *process) port(listener string) string {
	addr := p.listen[listener]
	return addr[strings.LastIndex(addr, ":")+1:]
}

func (p *process) url(path string) string { return "http://127.0.0.1:" + p.port("http") + path }

// api calls the API and returns the answer, which must be a success.
func (p *process) api(method, path string, body any) map[string]any {
	p.t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(p.t, err)
	req, err := http.NewRequestWithContext(p.t.Context(), method, p.url("/api/v1"+path), bytes.NewReader(raw))
	require.NoError(p.t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kazami-CSRF", p.csrf)
	resp, err := p.http.Do(req)
	require.NoError(p.t, err)
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	require.NoError(p.t, err)
	require.Equal(p.t, http.StatusOK, resp.StatusCode, "%s %s: %s", method, path, answer)
	out := map[string]any{}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		require.NoError(p.t, json.Unmarshal(answer, &out))
	}
	return out
}

// setUp passes the first-run wizard.
func (p *process) setUp() {
	p.t.Helper()
	p.api("POST", "/setup/verify", map[string]any{"code": p.code})
	p.api("POST", "/setup/apply", map[string]any{
		"org":    map[string]any{"name": "Acme", "slug": "acme", "timezone": "UTC", "timeFormat": "24"},
		"owner":  map[string]any{"name": "Owner", "email": "owner@example.com", "password": "owner-password-1", "lang": "en"},
		"signin": map[string]any{"sso": false}, "mail": map[string]any{"enabled": false}, "ai": map[string]any{"enabled": false},
		"data": map[string]any{"retention": map[string]any{"metrics": 30, "logs": 14}, "backups": false},
	})
	p.signIn()
}

func (p *process) signIn() {
	p.t.Helper()
	p.api("POST", "/auth/login", map[string]any{"email": "owner@example.com", "password": "owner-password-1"})
	p.csrf, _ = p.api("GET", "/me", nil)["csrfToken"].(string)
	require.NotEmpty(p.t, p.csrf)
}

// ingestKey creates a key of a new project.
func (p *process) ingestKey(project string) string {
	p.t.Helper()
	id := p.api("POST", "/orgs/acme/projects", map[string]any{"name": project, "tint": "blue"})["id"]
	return p.api("POST", "/orgs/acme/ingest-keys", map[string]any{"name": project, "project": id})["token"].(string)
}

// query returns the values of a query by a label.
func (p *process) query(query, label string) map[string]float64 {
	p.t.Helper()
	data := p.api("GET", "/orgs/acme/prom/api/v1/query?query="+url.QueryEscape(query), nil)["data"].(map[string]any)
	out := map[string]float64{}
	for _, row := range data["result"].([]any) {
		row := row.(map[string]any)
		name, _ := row["metric"].(map[string]any)[label].(string)
		v, err := strconv.ParseFloat(row["value"].([]any)[1].(string), 64)
		require.NoError(p.t, err)
		out[name] = v
	}
	return out
}

// Everything the hub has confirmed must be there after kill -9 in the middle of writing.
func TestKillKeepsConfirmedMetrics(t *testing.T) {
	dataDir := t.TempDir()
	hub := startProcess(t, dataDir, "127.0.0.1")
	hub.setUp()
	key := hub.ingestKey("Shop")

	const series = 50
	start := time.Now().Add(-30 * time.Minute)
	sent, confirmed := 0, 0
	// write sends one more point to every series: 1, 2, 3…
	write := func(h *process) bool {
		sent++
		req := &prompb.WriteRequest{}
		for i := range series {
			req.Timeseries = append(req.Timeseries, prompb.TimeSeries{
				Labels:  []prompb.Label{{Name: "__name__", Value: "kill_test"}, {Name: "n", Value: strconv.Itoa(i)}},
				Samples: []prompb.Sample{{Timestamp: start.Add(time.Duration(sent) * 100 * time.Millisecond).UnixMilli(), Value: float64(sent)}},
			})
		}
		raw, err := req.Marshal()
		require.NoError(t, err)
		r, err := http.NewRequestWithContext(t.Context(), "POST", h.url("/api/v1/write"), bytes.NewReader(snappy.Encode(nil, raw)))
		require.NoError(t, err)
		r.Header.Set("Content-Type", "application/x-protobuf")
		r.Header.Set("Content-Encoding", "snappy")
		r.Header.Set("Authorization", "Bearer "+key)
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			return false // killed
		}
		defer func() { _ = resp.Body.Close() }()
		require.Equal(t, http.StatusNoContent, resp.StatusCode)
		confirmed = sent
		return true
	}

	// The second round proves that a log cut by the first one is continued correctly.
	for range 2 {
		time.AfterFunc(700*time.Millisecond, func() { _ = hub.cmd.Process.Kill() })
		for write(hub) {
		}
		hub.kill()
		require.Greater(t, confirmed, 10)

		hub = startProcess(t, dataDir, "127.0.0.1")
		hub.signIn()
		last := hub.query("last_over_time(kill_test[1h])", "n")
		require.Len(t, last, series)
		for n, v := range last {
			// The request interrupted by kill may be written too: nobody told the sender about it.
			require.GreaterOrEqual(t, int(v), confirmed, "series %s", n)
			require.LessOrEqual(t, int(v), sent, "series %s", n)
		}
		lost := hub.query("min by (project) (count_over_time(kill_test[1h])) - max by (project) (last_over_time(kill_test[1h]))", "project")
		require.Len(t, lost, 1)
		for _, v := range lost {
			require.LessOrEqual(t, v, 0.0)
		}
		t.Logf("confirmed %d, sent %d, stored %v", confirmed, sent, last["0"])
	}
}
