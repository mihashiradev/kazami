//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
)

// write sends points as Prometheus does.
func (p *process) write(key string, series ...prompb.TimeSeries) {
	p.t.Helper()
	raw, err := (&prompb.WriteRequest{Timeseries: series}).Marshal()
	require.NoError(p.t, err)
	req, err := http.NewRequestWithContext(p.t.Context(), "POST", p.url("/api/v1/write"), bytes.NewReader(snappy.Encode(nil, raw)))
	require.NoError(p.t, err)
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("Content-Encoding", "snappy")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(p.t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(p.t, http.StatusNoContent, resp.StatusCode)
}

// The hub is killed while an alert is on: after its start nobody is told about the alert again, and
// the end of it is not lost.
func TestAlertsSurviveCrashOfHub(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var got []string
	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body struct {
			Kind  string
			Alert struct{ Labels map[string]string }
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		if body.Alert.Labels["host"] == "web" {
			got = append(got, body.Kind)
		}
	}))
	t.Cleanup(hook.Close)
	kinds := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, got...)
	}

	dir := t.TempDir()
	hub := startProcess(t, dir, "127.0.0.1")
	hub.setUp()
	key := hub.ingestKey("Shop")
	load := func(v float64) {
		hub.write(key, prompb.TimeSeries{
			Labels:  []prompb.Label{{Name: "__name__", Value: "load"}, {Name: "host", Value: "web"}},
			Samples: []prompb.Sample{{Timestamp: time.Now().UnixMilli(), Value: v}},
		})
	}
	load(95)
	channel := hub.api("POST", "/orgs/acme/channels", map[string]any{
		"type": "webhook", "name": "Hook", "config": map[string]any{"url": hook.URL}, "enabled": true, "sendResolved": true, "lang": "en",
	})["id"]
	hub.api("PUT", "/orgs/acme/routes/default", map[string]any{
		"name": "", "matchers": []any{}, "channels": []any{channel}, "continue": false, "groupBy": []string{"alertname"}, "waitMs": 0, "repeatMs": 3_600_000, "enabled": true,
	})
	hub.api("POST", "/orgs/acme/alert-rules", map[string]any{
		"name": "Load", "project": nil, "query": "load", "op": ">", "threshold": 90, "forMs": 0, "severity": "critical", "summary": "", "labels": []any{}, "enabled": true,
	})
	require.Eventually(t, func() bool { return len(kinds()) == 1 }, 20*time.Second, 100*time.Millisecond)
	// The hub writes down that a message is sent only after the answer to it. Killed in between, it
	// sends the message again, because a repeated alert is better than a lost one.
	sent := func() bool {
		log, _ := json.Marshal(hub.api("GET", "/orgs/acme/deliveries?status=ok", nil)["items"])
		return strings.Contains(string(log), `"host":"web"`)
	}
	for end := time.Now().Add(20 * time.Second); !sent(); time.Sleep(100 * time.Millisecond) {
		require.True(t, time.Now().Before(end), "the delivery is not written down")
	}

	hub.kill()
	hub = startProcess(t, dir, "127.0.0.1")
	hub.signIn()
	load(96)
	time.Sleep(12 * time.Second) // two plans of messages
	require.Equal(t, []string{"fired"}, kinds())

	load(10)
	require.Eventually(t, func() bool { return len(kinds()) > 1 }, 90*time.Second, 200*time.Millisecond)
	require.Equal(t, []string{"fired", "resolved"}, kinds())
}
