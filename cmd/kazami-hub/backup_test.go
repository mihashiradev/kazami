package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"

	"github.com/mihashiradev/kazami/internal/config"
	"github.com/mihashiradev/kazami/internal/objstore/s3test"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const loginBody = `{"email":"owner@example.com","password":"correct horse battery"}`

func (h *testHub) ok(method, path, body string) map[string]any {
	h.t.Helper()
	code, text := h.send(method, path, body)
	require.Less(h.t, code, 300, "%s %s: %s", method, path, text)
	var out map[string]any
	if text != "" {
		require.NoError(h.t, json.Unmarshal([]byte(text), &out))
	}
	return out
}

func (h *testHub) login() {
	h.t.Helper()
	h.ok("POST", "/auth/login", loginBody)
	h.csrf = h.ok("GET", "/me", "")["csrfToken"].(string)
}

// ingest sends data with a key.
func (h *testHub) ingest(path, key, encoding string, body []byte) {
	h.t.Helper()
	req, err := http.NewRequestWithContext(h.t.Context(), "POST", h.base[:len(h.base)-len("/api/v1")]+path, bytes.NewReader(body))
	require.NoError(h.t, err)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/x-protobuf")
	if encoding != "" {
		req.Header.Set("Content-Encoding", encoding)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(h.t, err)
	require.NoError(h.t, resp.Body.Close())
	require.Less(h.t, resp.StatusCode, 300)
}

func (h *testHub) metric(key string, at time.Time, v float64) {
	h.t.Helper()
	raw, err := (&prompb.WriteRequest{Timeseries: []prompb.TimeSeries{{
		Labels: []prompb.Label{{Name: "__name__", Value: "orders"}}, Samples: []prompb.Sample{{Timestamp: at.UnixMilli(), Value: v}},
	}}}).Marshal()
	require.NoError(h.t, err)
	h.ingest(agentproto.PathMetrics, key, "snappy", snappy.Encode(nil, raw))
}

func (h *testHub) logLine(key string, at time.Time, text string) {
	h.t.Helper()
	ld := plog.NewLogs()
	rl := ld.ResourceLogs().AppendEmpty()
	rl.Resource().Attributes().PutStr("service.name", "shop")
	rec := rl.ScopeLogs().AppendEmpty().LogRecords().AppendEmpty()
	rec.Body().SetStr(text)
	rec.SetTimestamp(pcommon.NewTimestampFromTime(at))
	raw, err := plogotlp.NewExportRequestFromLogs(ld).MarshalProto()
	require.NoError(h.t, err)
	h.ingest("/otlp/v1/logs", key, "", raw)
}

// value is the last value of the metric in the last hour, "" if there is none.
func (h *testHub) value() string {
	h.t.Helper()
	res := h.ok("GET", "/orgs/acme/prom/api/v1/query?query="+url.QueryEscape("last_over_time(orders[1h])"), "")
	rows := res["data"].(map[string]any)["result"].([]any)
	if len(rows) == 0 {
		return ""
	}
	return rows[0].(map[string]any)["value"].([]any)[1].(string)
}

func (h *testHub) messages() (out []string) {
	h.t.Helper()
	now := time.Now()
	res := h.ok("POST", "/orgs/acme/logs/search", fmt.Sprintf(`{"from":%q,"to":%q}`, now.Add(-time.Hour).Format(time.RFC3339), now.Add(time.Minute).Format(time.RFC3339)))
	for _, l := range res["lines"].([]any) {
		out = append(out, l.(map[string]any)["message"].(string))
	}
	return out
}

// tool runs a command as from a terminal.
func command(env func(string) string, args ...string) (int, string) {
	var out bytes.Buffer
	code := run(args, env, &out, &out)
	return code, out.String()
}

// A hub makes a backup, and a clean machine becomes the same hub.
func TestBackupAndRestore(t *testing.T) {
	root := t.TempDir()
	first, copies := filepath.Join(root, "first"), filepath.Join(root, "copies")
	server := s3test.New(t)
	hub := startHub(t, first)
	_, out := command(testEnv, "setup-code", "--data-dir", first)
	hub.ok("POST", "/setup/verify", `{"code":"`+regexp.MustCompile(`^[0-9A-Z]{4}-[0-9A-Z]{4}`).FindString(out)+`"}`)
	code, out := hub.send("POST", "/setup/apply", applyBody) // answers with a stream
	require.Equal(t, http.StatusOK, code, out)
	hub.login()
	shop := hub.ok("POST", "/orgs/acme/projects", `{"name":"Shop","tint":"blue"}`)["id"].(string)
	key := hub.ok("POST", "/orgs/acme/ingest-keys", `{"name":"shop","project":"`+shop+`"}`)["token"].(string)
	start := time.Now()
	hub.metric(key, start.Add(-time.Minute), 1)
	hub.logLine(key, start.Add(-time.Minute), "first line")

	// The working hub writes to a bucket.
	storage := fmt.Sprintf(`{"provider":"s3","endpoint":%q,"region":"us-east-1","bucket":%q,"prefix":"acme","pathStyle":true,"verifyTls":true,"accessKeyId":%q,"secret":%q}`,
		server.URL, s3test.Bucket, s3test.KeyID, s3test.Secret)
	hub.ok("PATCH", "/instance/backups/settings", `{"enabled":true,"storage":`+storage+`}`)
	hub.ok("POST", "/instance/backups", "")
	var b map[string]any
	require.Eventually(t, func() bool {
		b = hub.ok("GET", "/instance/backups", "")["items"].([]any)[0].(map[string]any)
		return b["state"] != "running"
	}, 30*time.Second, 50*time.Millisecond)
	require.Equal(t, "ok", b["state"], b)
	hub.metric(key, start, 2)
	hub.logLine(key, start, "second line")
	hub.stop()

	// The stopped one writes to a directory.
	code, out = command(testEnv, "backup", "--data-dir", first)
	require.Equal(t, exitError, code)
	require.Contains(t, out, "--to is required")
	code, out = command(testEnv, "backup", "--data-dir", first, "--to", copies)
	require.Equal(t, exitOK, code, out)
	name := regexp.MustCompile(`Backup (\S+) is ready`).FindStringSubmatch(out)
	require.Len(t, name, 2, out)

	restore := func(env func(string) string, args ...string) (int, string) {
		return command(env, append([]string{"restore"}, args...)...)
	}
	second := filepath.Join(root, "second")
	code, out = restore(testEnv, "--data-dir", second)
	require.Equal(t, exitError, code)
	require.Contains(t, out, "--from")
	code, out = restore(testEnv, "--data-dir", second, "--from", copies, "--list")
	require.Equal(t, exitOK, code, out)
	require.Contains(t, out, name[1])
	code, out = restore(testEnv, "--data-dir", second, "--from", copies, "--verify-only")
	require.Equal(t, exitOK, code, out)
	require.Contains(t, out, "not damaged")
	require.NoDirExists(t, second, "checks write nothing")
	other := func(name string) string {
		if name == config.EnvSecretKey {
			return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
		}
		return testEnv(name)
	}
	code, out = restore(other, "--data-dir", second, "--from", copies)
	require.Equal(t, exitError, code)
	require.Contains(t, out, config.EnvSecretKey)
	require.NoFileExists(t, filepath.Join(second, "meta.db"))
	code, out = restore(testEnv, "--data-dir", first, "--from", copies)
	require.Equal(t, exitError, code)
	require.Contains(t, out, "already")

	code, out = restore(testEnv, "--data-dir", second, "--from", copies, "--backup", name[1])
	require.Equal(t, exitOK, code, out)
	require.NoDirExists(t, filepath.Join(second, restoring))
	hub = startHub(t, second)
	hub.login()
	require.Equal(t, "2", hub.value())
	require.Equal(t, []string{"second line", "first line"}, hub.messages())
	hub.metric(key, time.Now(), 3)
	require.Equal(t, "3", hub.value(), "keys work, new points are accepted")
	hub.stop()

	// The same from the bucket, with the state at that time. Keys come from the environment.
	aws := func(name string) string {
		return map[string]string{envKeyID: s3test.KeyID, envSecret: s3test.Secret, envEndpoint: server.URL}[name] + testEnv(name)
	}
	third := filepath.Join(root, "third")
	code, out = restore(aws, "--data-dir", third, "--from", "s3://"+s3test.Bucket+"/acme")
	require.Equal(t, exitOK, code, out)
	require.NotContains(t, out, s3test.Secret)
	hub = startHub(t, third)
	hub.login()
	require.Equal(t, "1", hub.value())
	require.Equal(t, []string{"first line"}, hub.messages())
	hub.stop()

	// One project goes back to that time, the storage is known from the settings of the hub.
	code, out = restore(testEnv, "--data-dir", first, "--project", "acme/nope")
	require.Equal(t, exitError, code)
	require.Contains(t, out, "acme/"+shop)
	code, out = restore(testEnv, "--data-dir", first, "--project", "acme/"+shop)
	require.Equal(t, exitOK, code, out)
	trash, err := os.ReadDir(filepath.Join(first, "trash"))
	require.NoError(t, err)
	require.Len(t, trash, 1)
	hub = startHub(t, first)
	hub.login()
	require.Equal(t, "1", hub.value())
	require.Equal(t, []string{"first line"}, hub.messages())
}
