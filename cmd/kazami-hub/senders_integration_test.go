//go:build integration

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/platform/dockertest"
)

const (
	prometheusImage = "prom/prometheus:v3.17.0"
	alloyImage      = "grafana/alloy:v1.23.0"
	collectorImage  = "otel/opentelemetry-collector-contrib:0.167.0"

	// hostName is the machine of the test as containers see it.
	hostName = "host.docker.internal"
	addHost  = "--add-host=" + hostName + ":host-gateway"
)

// Real programs send metrics with the settings the UI offers, and the data is visible to queries.
func TestRealSenders(t *testing.T) {
	t.Parallel()
	// Docker Desktop reaches the loopback address of the machine, plain Docker does not.
	host := "127.0.0.1"
	if runtime.GOOS == "linux" {
		host = "0.0.0.0"
	}
	hub := startProcess(t, t.TempDir(), host)
	hub.setUp()
	hubURL := "http://" + hostName + ":" + hub.port("http")
	writeURL := hubURL + "/api/v1/write"

	config := func(name, text string) (option string) {
		file := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(file, []byte(text), 0o644))
		return file + ":/config/" + name + ":ro"
	}
	promtool := func(protocol, metric, key string) (string, error) {
		cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "-i", addHost, "--entrypoint", "promtool", prometheusImage,
			"push", "metrics", "--header", "Authorization=Bearer "+key, "--protobuf_message", protocol, "--label", "job=push", hubURL) // promtool adds the path itself
		cmd.Stdin = strings.NewReader("# HELP " + metric + " Pushed by hand.\n# TYPE " + metric + " gauge\n" + metric + "{shop=\"north\"} 42\n")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	keys := map[string]string{}
	for _, project := range []string{"push", "prometheus", "alloy", "collector"} {
		keys[project] = hub.ingestKey(project)
	}
	out, err := promtool("prometheus.WriteRequest", "pushed", keys["push"])
	require.NoError(t, err, out)
	// The answer must say which protocol to choose.
	out, err = promtool("io.prometheus.write.v2.Request", "pushed_v2", keys["push"])
	require.Error(t, err)
	require.Contains(t, out, "only remote write 1.0 is supported")

	dockertest.Start(t, prometheusImage, []string{addHost, "-v", config("prometheus.yml", fmt.Sprintf(`
global: { scrape_interval: 1s, scrape_timeout: 1s }
scrape_configs:
  - { job_name: self, static_configs: [{ targets: ["localhost:9090"] }] }
remote_write:
  - url: %s
    authorization:
      credentials: %s
`, writeURL, keys["prometheus"]))}, "--config.file=/config/prometheus.yml")

	dockertest.Start(t, alloyImage, []string{addHost, "-v", config("config.alloy", fmt.Sprintf(`
prometheus.exporter.self "self" { }
prometheus.scrape "self" {
  targets         = prometheus.exporter.self.self.targets
  scrape_interval = "1s"
  scrape_timeout  = "1s"
  forward_to      = [prometheus.remote_write.kazami.receiver]
}
prometheus.remote_write "kazami" {
  endpoint {
    url          = "%s"
    bearer_token = "%s"
  }
}
`, writeURL, keys["alloy"]))}, "run", "--storage.path=/tmp/alloy", "/config/config.alloy")

	// The collector sends the same metrics over HTTP and gRPC.
	dockertest.Start(t, collectorImage, []string{addHost, "-v", config("collector.yaml", fmt.Sprintf(`
receivers:
  hostmetrics: { collection_interval: 1s, scrapers: { memory: {} } }
processors:
  resource/http: { attributes: [{ key: service.name, value: over-http, action: upsert }] }
  resource/grpc: { attributes: [{ key: service.name, value: over-grpc, action: upsert }] }
exporters:
  otlphttp/kazami:
    endpoint: http://%[1]s:%[2]s
    headers:
      Authorization: Bearer %[4]s
  otlp/kazami:
    endpoint: %[1]s:%[3]s
    tls: { insecure: true }
    headers:
      Authorization: Bearer %[4]s
service:
  pipelines:
    metrics/http: { receivers: [hostmetrics], processors: [resource/http], exporters: [otlphttp/kazami] }
    metrics/grpc: { receivers: [hostmetrics], processors: [resource/grpc], exporters: [otlp/kazami] }
`, hostName, hub.port("otlp-http"), hub.port("otlp-grpc"), keys["collector"]))}, "--config=/config/collector.yaml")

	require.Equal(t, map[string]float64{"north": 42}, hub.query(`pushed{project="push",job="push"}`, "shop"))
	for _, tc := range []struct{ query, label, want string }{
		{`up{job="self"}`, "project", "prometheus"},
		{`alloy_build_info`, "project", "alloy"},
		{`count by (job) ({__name__=~"system_memory_usage.*",project="collector"})`, "job", "over-http"},
		{`count by (job) ({__name__=~"system_memory_usage.*",project="collector"})`, "job", "over-grpc"},
	} {
		// Every key writes only to its own project.
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			require.Contains(c, hub.query(tc.query, tc.label), tc.want)
		}, 30*time.Second, 500*time.Millisecond, tc.query)
	}

	// The hub knows every program by itself.
	sources := map[string]map[string]any{}
	for _, one := range hub.api("GET", "/orgs/acme/sources", nil)["items"].([]any) {
		s := one.(map[string]any)
		sources[fmt.Sprint(s["project"], " ", s["kind"], " ", s["name"])] = s
	}
	for _, name := range []string{"prometheus remote_write prometheus", "alloy remote_write alloy", "collector otlp over-http", "collector otlp over-grpc"} {
		require.Contains(t, sources, name)
	}
	// Two services of one collector may belong to different projects.
	hub.api("PATCH", "/orgs/acme/sources/"+sources["collector otlp over-grpc"]["id"].(string), map[string]any{"project": "push"})
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		require.Equal(c, map[string]float64{"over-grpc": 1}, hub.query(`count by (job) (count by (job) ({__name__=~"system_memory_usage.*",project="push"}))`, "job"))
	}, 30*time.Second, 500*time.Millisecond)
}
