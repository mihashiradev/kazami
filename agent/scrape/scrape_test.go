package scrape

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// machine is a machine whose containers a test controls.
type machine struct {
	t *testing.T

	mu     sync.Mutex
	boxes  []containers.Container
	series map[string]float64 // by source, name, container and instance
	labels map[string]map[string]string
	types  map[string]string
}

func (m *machine) Current() ([]containers.Container, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.boxes, "29", nil
}

func (m *machine) push(source string, body []byte) {
	raw, err := snappy.Decode(nil, body)
	require.NoError(m.t, err)
	var in prompb.WriteRequest
	require.NoError(m.t, in.Unmarshal(raw))
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range in.Timeseries {
		all := map[string]string{}
		for _, l := range s.Labels {
			require.NotContains(m.t, all, l.Name)
			all[l.Name] = l.Value
		}
		name := strings.TrimSuffix(source+"/"+all["__name__"]+"/"+all["container"], "/")
		m.series[name], m.labels[name] = s.Samples[0].Value, all
	}
	for _, one := range in.Metadata {
		m.types[one.MetricFamilyName] = one.Type.String()
	}
}

func setup(t *testing.T, allow ...string) (*machine, *Collector) {
	m := &machine{t: t, series: map[string]float64{}, labels: map[string]map[string]string{}, types: map[string]string{}}
	var nets []netip.Prefix
	for _, one := range allow {
		nets = append(nets, netip.MustParsePrefix(one))
	}
	return m, New(Options{
		Containers: m, Allow: nets, Push: m.push, Changed: func() {}, Log: slog.New(slog.DiscardHandler),
		Gateways: func(context.Context) (map[string]string, error) { return map[string]string{"task": "127.0.0.9"}, nil },
	})
}

func exporter(t *testing.T, h http.HandlerFunc) (raw, port string) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	return srv.URL + "/metrics", u.Port()
}

// try reads a target once.
func (c *Collector) try(t *testing.T, target *agentproto.ScrapeTarget) *agentproto.ScrapeStatus {
	t.Helper()
	target.Id, target.Name, target.TimeoutS = "s1", "app", 1
	c.Apply([]*agentproto.ScrapeTarget{target})
	c.read(t.Context(), target, true)
	require.Len(t, c.Report(), 1)
	return c.Report()[0]
}

func box(name, state, ip string, labels map[string]string) containers.Container {
	return containers.Container{Summary: docker.Summary{
		ID: name, Names: []string{"/" + name}, State: state, Labels: labels,
		NetworkSettings: struct{ Networks map[string]docker.Network }{map[string]docker.Network{"net": {IPAddress: ip}}},
	}}
}

func TestReadsProgram(t *testing.T) {
	m, c := setup(t)
	at, port := exporter(t, func(w http.ResponseWriter, r *http.Request) {
		if _, secret, _ := r.BasicAuth(); secret != "s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = fmt.Fprint(w, "# TYPE hits counter\nhits{job=\"own\",host=\"fake\"} 7\n# TYPE took histogram\ntook_bucket{le=\"+Inf\"} 1\nempty NaN\n")
	})
	res := c.try(t, &agentproto.ScrapeTarget{Url: at})
	require.Equal(t, agentproto.ScrapeHTTP, res.GetCode())
	require.Equal(t, "401", res.GetDetail())
	require.Zero(t, m.series["s1/up"])
	require.Contains(t, m.series, "s1/up")

	res = c.try(t, &agentproto.ScrapeTarget{Url: at, Auth: "basic", Username: "u", Secret: "s3cret"})
	require.Empty(t, res.GetCode())
	require.EqualValues(t, 3, res.GetSamples())
	require.InDelta(t, 1, m.series["s1/up"], 0)
	require.InDelta(t, 7, m.series["s1/hits"], 0)
	require.Equal(t, map[string]string{"__name__": "hits", "job": "app", "exported_job": "own", "host": "fake", "instance": "127.0.0.1:" + port}, m.labels["s1/hits"])
	require.NotContains(t, m.series, "s1/empty")
	require.Equal(t, map[string]string{"hits": "COUNTER", "took": "HISTOGRAM"}, m.types)
}

func TestFindsContainers(t *testing.T) {
	m, c := setup(t)
	_, port := exporter(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "hits 7\n") })
	target := func(name string) *agentproto.ScrapeTarget {
		return &agentproto.ScrapeTarget{Url: "http://db:" + port + "/metrics", Container: name}
	}
	require.Equal(t, agentproto.ScrapeGone, c.try(t, target("db")).GetCode())
	m.boxes = []containers.Container{box("db", "exited", "127.0.0.1", nil)}
	require.Equal(t, agentproto.ScrapeStopped, c.try(t, target("db")).GetCode())
	require.Empty(t, m.series, "a container that does not run is not a program that is down")

	m.boxes[0].Summary.State = "running"
	require.Empty(t, c.try(t, target("db")).GetCode())
	require.Equal(t, map[string]string{"__name__": "hits", "job": "app", "instance": "db:" + port, "container": "db", "service": "db"}, m.labels["s1/hits/db"])

	// The address is in a network that the machine is not in: it could be somebody else outside.
	m.boxes = []containers.Container{box("db", "running", "203.0.113.7", nil)}
	res := c.try(t, target("db"))
	require.Equal(t, agentproto.ScrapeNoWay, res.GetCode())
	require.Equal(t, "db", res.GetDetail())
	// But a published port leads there, and Swarm has a way of its own.
	m.boxes[0].Ports = []docker.Port{{IP: "0.0.0.0", PrivatePort: 1, PublicPort: 1, Type: "tcp"}}
	require.Equal(t, agentproto.ScrapeNoWay, c.try(t, target("db")).GetCode())
	require.Equal(t, "127.0.0.1:8080", published(&containers.Container{Summary: docker.Summary{Ports: []docker.Port{{IP: "::", PrivatePort: 9187, PublicPort: 8080, Type: "tcp"}}}}, "9187"))
	task := box("shop_db.1.task", "running", "10.0.1.5", map[string]string{"com.docker.swarm.task.id": "task", "com.docker.swarm.service.name": "shop_db", "com.docker.stack.namespace": "shop"})
	task.ID = "task"
	m.boxes = []containers.Container{task}
	places, err := c.places(t.Context(), target("shop/db"))
	require.NoError(t, err)
	require.Equal(t, "127.0.0.9:"+port, places[0].dial)

	// Containers in the network of the machine, or in the network of another container.
	m.boxes = []containers.Container{box("host", "running", "", nil), box("side", "running", "", nil)}
	m.boxes[0].HostConfig.NetworkMode, m.boxes[1].HostConfig.NetworkMode = "host", "container:host"
	require.Empty(t, c.try(t, target("side")).GetCode())
}

func TestAllContainersOfService(t *testing.T) {
	m, c := setup(t)
	_, port := exporter(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "hits 7\n") })
	labels := map[string]string{"com.docker.compose.project": "shop", "com.docker.compose.service": "api"}
	m.boxes = []containers.Container{box("shop-api-1", "running", "127.0.0.1", labels), box("shop-api-2", "running", "127.0.0.1", labels), box("other", "running", "127.0.0.1", nil)}
	res := c.try(t, &agentproto.ScrapeTarget{Url: "http://api:" + port + "/metrics", Container: "shop/api"})
	require.Empty(t, res.GetCode())
	require.EqualValues(t, 2, res.GetSamples())
	require.InDelta(t, 7, m.series["s1/hits/shop-api-1"]+m.series["s1/hits/shop-api-2"]-7, 0)
	require.Equal(t, "api", m.labels["s1/hits/shop-api-1"]["service"])
	require.NotContains(t, m.series, "s1/up/other")
}

func TestForbiddenAddresses(t *testing.T) {
	m, c := setup(t, "198.51.100.0/24", "169.254.0.0/16", "100.0.0.0/8")
	m.boxes = []containers.Container{box("db", "running", "203.0.113.7", nil)}
	places, err := c.places(t.Context(), &agentproto.ScrapeTarget{Url: "http://x/"})
	require.NoError(t, err)
	nets := []netip.Prefix{netip.MustParsePrefix("10.1.0.5/16")}
	for text, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "10.1.0.5": true, "203.0.113.7": true, "198.51.100.9": true,
		"10.1.0.6": false, "8.8.8.8": false, "203.0.113.8": false,
		"169.254.169.254": false, "100.100.100.200": false, "fe80::1": false, "0.0.0.0": false, "64:ff9b::a9fe:a9fe": false,
	} {
		require.Equal(t, want, c.allowed(netip.MustParseAddr(text), places[0], nets) == nil, text)
	}
	require.Equal(t, agentproto.ScrapeForbidden, c.try(t, &agentproto.ScrapeTarget{Url: "http://192.0.2.1/metrics"}).GetCode())
	require.Zero(t, m.series["s1/up"])
}

func TestBadAnswers(t *testing.T) {
	m, c := setup(t)
	secret, _ := exporter(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "good 1\n<html>top secret</html>")
	})
	answer := func(h http.HandlerFunc) string {
		at, _ := exporter(t, h)
		res := c.try(t, &agentproto.ScrapeTarget{Url: at})
		require.NotContains(t, res.GetDetail(), "secret")
		return res.GetCode()
	}
	require.Equal(t, agentproto.ScrapeFormat, answer(func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "good 1\n<html>top secret</html>") }))
	require.NotContains(t, m.series, "s1/good", "nothing of a broken answer is sent")
	require.Equal(t, agentproto.ScrapeHTTP, answer(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, secret, http.StatusFound) }))
	require.Equal(t, agentproto.ScrapeTooBig, answer(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, maxAnswer+1)) }))
	require.Equal(t, agentproto.ScrapeTooMany, answer(func(w http.ResponseWriter, _ *http.Request) {
		for i := range maxSeries + 1 {
			_, _ = fmt.Fprintf(w, "hits{n=\"%d\"} 1\n", i)
		}
	}))
	require.Equal(t, agentproto.ScrapeTimeout, answer(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	free, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	at := "http://" + free.Addr().String()
	require.NoError(t, free.Close())
	require.Equal(t, agentproto.ScrapeRefused, c.try(t, &agentproto.ScrapeTarget{Url: at}).GetCode())
	require.Equal(t, agentproto.ScrapeTLS, c.try(t, &agentproto.ScrapeTarget{Url: strings.Replace(secret, "http:", "https:", 1)}).GetCode())
}

func TestFollowsList(t *testing.T) {
	m, c := setup(t)
	at, _ := exporter(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "hits 7\n") })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()
	target := func() *agentproto.ScrapeTarget {
		return &agentproto.ScrapeTarget{Id: "s1", Name: "app", Url: at, IntervalS: 60, TimeoutS: 5}
	}
	c.Apply([]*agentproto.ScrapeTarget{target()})
	has := func(n int) func() bool { return func() bool { return len(c.Report()) == n } }
	require.Eventually(t, has(1), 5*time.Second, 10*time.Millisecond, "it is read at once")
	c.Apply([]*agentproto.ScrapeTarget{target()})
	require.Len(t, c.Report(), 1, "the same list changes nothing")
	c.Apply(nil)
	require.Eventually(t, has(0), 5*time.Second, 10*time.Millisecond)
	cancel()
	require.NoError(t, <-done)
	m.mu.Lock()
	defer m.mu.Unlock()
	require.InDelta(t, 7, m.series["s1/hits"], 0)
}
