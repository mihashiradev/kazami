package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// sample makes a series: sample(at, 1, "__name__", "up").
func sample(at time.Time, v float64, pairs ...string) prompb.TimeSeries {
	ts := prompb.TimeSeries{Samples: []prompb.Sample{{Timestamp: at.UnixMilli(), Value: v}}}
	for i := 0; i < len(pairs); i += 2 {
		ts.Labels = append(ts.Labels, prompb.Label{Name: pairs[i], Value: pairs[i+1]})
	}
	return ts
}

func (h *hub) request(path, key, contentType string, body []byte, headers ...string) result {
	h.t.Helper()
	req := httptest.NewRequest("POST", "https://hub.example.com"+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return h.client().send(req, func(*http.Cookie) bool { return false })
}

// write sends points as Prometheus does.
func (h *hub) write(key string, series ...prompb.TimeSeries) result {
	h.t.Helper()
	raw, err := (&prompb.WriteRequest{Timeseries: series, Metadata: []prompb.MetricMetadata{
		{Type: prompb.MetricMetadata_GAUGE, MetricFamilyName: "up", Help: "Is it alive"},
	}}).Marshal()
	require.NoError(h.t, err)
	return h.request("/api/v1/write", key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy")
}

func newProject(b *client, name string) (id string) {
	b.h.t.Helper()
	return b.ok("POST", "/orgs/acme/projects", m{"name": name, "tint": "blue"}).at("id").(string)
}

func newKey(b *client, name string, project any) (id, secret string) {
	b.h.t.Helper()
	res := b.ok("POST", "/orgs/acme/ingest-keys", m{"name": name, "project": project})
	return res.at("id").(string), res.at("token").(string)
}

// values runs a query and returns values by a label.
func values(b *client, query, label string) map[string]string {
	b.h.t.Helper()
	res := b.ok("GET", "/orgs/acme/prom/api/v1/query?query="+url.QueryEscape(query), nil)
	out := map[string]string{}
	for _, row := range res.at("data", "result").([]any) {
		name, _ := row.(m)["metric"].(m)[label].(string)
		out[name] = row.(m)["value"].([]any)[1].(string)
	}
	return out
}

func TestRefusedDataRaisesAlert(t *testing.T) {
	h, owner := ready(t)
	shop := newProject(owner, "Shop")
	_, key := newKey(owner, "Prometheus", shop)
	found := func() []m {
		return slices.DeleteFunc(items(owner.ok("GET", "/orgs/acme/alerts", nil)), func(a m) bool { return a["rule"] != "hub-ingest" })
	}
	bad := func() {
		require.Equal(t, 400, h.write(key, sample(h.now().Add(-48*time.Hour), 1, "__name__", "up")).code)
	}
	bad()
	h.evaluate()
	h.wait(4 * time.Minute)
	h.evaluate()
	h.wait(4 * time.Minute)
	h.evaluate()
	require.Empty(t, found(), "it was refused only once")
	for range 5 {
		bad()
		h.evaluate()
		h.wait(90 * time.Second)
	}
	list := found()
	require.Len(t, list, 1)
	require.Equal(t, "Prometheus", list[0]["labels"].(m)["key"], list[0])
	require.Equal(t, shop, list[0]["project"])
}

func TestIngestKeys(t *testing.T) {
	h, owner := ready(t)
	shop := newProject(owner, "Shop")
	owner.do("POST", "/orgs/acme/ingest-keys", m{"name": " "}).fails(422, "validation_failed")
	owner.do("POST", "/orgs/acme/ingest-keys", m{"name": "k", "project": "nope"}).fails(422, "validation_failed")

	id, secret := newKey(owner, "Prometheus", shop)
	require.Regexp(t, `^kz_ing_`, secret)
	require.Equal(t, 204, h.write(secret, sample(h.now(), 1, "__name__", "up", "job", "api")).code)

	list := owner.ok("GET", "/orgs/acme/ingest-keys", nil)
	require.NotContains(t, list.text, secret)
	key := find(t, items(list), "id", id)
	require.Equal(t, "Olha", key["createdBy"])
	require.Equal(t, shop, key["project"])
	require.Equal(t, "203.0.113.5", key["lastUsedIp"])
	require.NotNil(t, key["lastUsedAt"])
	require.Nil(t, key["rejected"])

	// Refused points are visible next to the key.
	res := h.write(secret, sample(h.now().Add(-48*time.Hour), 1, "__name__", "up"), sample(h.now(), 2, "__name__", "up"))
	require.Equal(t, 400, res.code)
	require.Contains(t, res.text, "too_old: 1")
	key = find(t, items(owner.ok("GET", "/orgs/acme/ingest-keys", nil)), "id", id)
	require.Equal(t, "too_old", key["rejected"].(m)["reason"])

	owner.do("DELETE", "/orgs/acme/ingest-keys/"+id, nil).fails(409, "key_active")
	owner.ok("POST", "/orgs/acme/ingest-keys/"+id+"/revoke", nil)
	owner.ok("POST", "/orgs/acme/ingest-keys/"+id+"/revoke", nil) // once more changes nothing
	require.Equal(t, 401, h.write(secret, sample(h.now(), 1, "__name__", "up")).code, "a revoked key stops at once")
	owner.ok("DELETE", "/orgs/acme/ingest-keys/"+id, nil)
	require.Empty(t, items(owner.ok("GET", "/orgs/acme/ingest-keys", nil)))
	owner.do("DELETE", "/orgs/acme/ingest-keys/"+id, nil).fails(404, "not_found")

	log := owner.ok("GET", "/orgs/acme/audit", nil).text
	for _, action := range []string{"createIngestKey", "revokeIngestKey", "removeIngestKey"} {
		require.Contains(t, log, action)
	}
	require.NotContains(t, h.log.String(), secret)
}

func TestIngestKeyRights(t *testing.T) {
	h, owner := ready(t)
	shop, lab := newProject(owner, "Shop"), newProject(owner, "Lab")
	shopKey, _ := newKey(owner, "shop", shop)
	labKey, _ := newKey(owner, "lab", lab)
	orgKey, _ := newKey(owner, "org", nil)

	// This person has rights only in one project.
	ann := invite(h, owner, "ann@example.com", newRole(owner, "Nobody", nil))
	ann.do("GET", "/orgs/acme/ingest-keys", nil).fails(403, "forbidden")
	owner.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ann@example.com", "role": "admin"})
	list := items(ann.ok("GET", "/orgs/acme/ingest-keys", nil))
	require.Len(t, list, 1)
	require.Equal(t, shopKey, list[0]["id"])
	newKey(ann, "mine", shop)
	ann.do("POST", "/orgs/acme/ingest-keys", m{"name": "k", "project": lab}).fails(403, "forbidden")
	ann.do("POST", "/orgs/acme/ingest-keys", m{"name": "k"}).fails(403, "forbidden")
	for _, id := range []string{labKey, orgKey} {
		ann.do("POST", "/orgs/acme/ingest-keys/"+id+"/revoke", nil).fails(404, "not_found")
	}
	ann.ok("POST", "/orgs/acme/ingest-keys/"+shopKey+"/revoke", nil)
}

// Data of a project is visible only to those who may read it, whatever they ask.
func TestProjectIsolation(t *testing.T) {
	h, owner := ready(t)
	shop, lab := newProject(owner, "Shop"), newProject(owner, "Lab")
	_, shopKey := newKey(owner, "shop", shop)
	_, labKey := newKey(owner, "lab", lab)
	_, orgKey := newKey(owner, "org", nil)
	for key, v := range map[string]float64{shopKey: 1, labKey: 2, orgKey: 3} {
		// Every sender says that it belongs to Shop.
		require.Equal(t, 204, h.write(key, sample(h.now(), v, "__name__", "up", "project", shop, "from", strconv.Itoa(int(v)))).code)
	}
	require.Equal(t, map[string]string{shop: "1", lab: "2", "": "3"}, values(owner, "up", "project"))
	require.Equal(t, map[string]string{lab: "2"}, values(owner, `up{project="`+lab+`"}`, "project"))
	require.Equal(t, map[string]string{"": "6"}, values(owner, `sum(up)`, "project"))

	ann := invite(h, owner, "ann@example.com", newRole(owner, "Nobody", nil))
	owner.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ann@example.com", "role": "viewer"})
	for _, query := range []string{`up`, `up{project="` + shop + `"}`, `up{project=~".+"}`, `up{project!=""}`} {
		require.Equal(t, map[string]string{shop: "1"}, values(ann, query, "project"), query)
	}
	for _, query := range []string{`up{project="` + lab + `"}`, `up{project=""}`, `up offset 1h`} {
		require.Empty(t, values(ann, query, "project"), query)
	}
	// The same question of the owner is answered from the cache, but not for others.
	require.Equal(t, map[string]string{"": "1"}, values(ann, `sum(up)`, "project"))

	const prom = "/orgs/acme/prom/api/v1"
	all := url.QueryEscape(`{__name__=~".+"}`)
	require.Len(t, ann.ok("GET", prom+"/series?match[]="+all, nil).at("data"), 1)
	require.Equal(t, []any{"1"}, ann.ok("GET", prom+"/label/from/values", nil).at("data"))
	require.Equal(t, []any{"1", "2", "3"}, owner.ok("GET", prom+"/label/from/values", nil).at("data"))
	require.Equal(t, []any{shop}, ann.ok("GET", prom+"/label/project/values", nil).at("data"))
	up := find(t, items(ann.ok("GET", "/orgs/acme/metrics/catalog", nil)), "name", "up")
	require.EqualValues(t, 1, up["series"])
	require.EqualValues(t, 3, find(t, items(owner.ok("GET", "/orgs/acme/metrics/catalog", nil)), "name", "up")["series"])

	bob := invite(h, owner, "bob@example.com", newRole(owner, "Nobody 2", nil))
	bob.do("GET", prom+"/query?query=up", nil).fails(403, "forbidden")
	bob.do("GET", "/orgs/acme/metrics/catalog", nil).fails(403, "forbidden")
}

func TestOrgIsolation(t *testing.T) {
	h, owner := ready(t)
	_, acme := newKey(owner, "acme", nil)
	owner.ok("POST", "/orgs", m{"name": "Other", "slug": "other"})
	owner.signedIn()
	other := owner.ok("POST", "/orgs/other/ingest-keys", m{"name": "other"}).at("token").(string)
	require.Equal(t, 204, h.write(acme, sample(h.now(), 1, "__name__", "up")).code)
	require.Equal(t, 204, h.write(other, sample(h.now(), 2, "__name__", "up")).code)
	require.Equal(t, map[string]string{"": "1"}, values(owner, "up", "job"))
	require.Contains(t, owner.ok("GET", "/orgs/other/prom/api/v1/query?query=up", nil).text, `"2"`)

	// A script asks in the organization of its token.
	token := owner.ok("POST", "/orgs/acme/api-tokens", m{"name": "script", "scope": "read"}).at("token").(string)
	script := h.client()
	script.bearer = token
	res := script.ok("GET", "/query?query=up", nil)
	require.Contains(t, res.text, `"1"`)
	require.NotContains(t, res.text, `"2"`)
	require.GreaterOrEqual(t, script.do("GET", "/orgs/other/prom/api/v1/query?query=up", nil).code, 400)
	owner.do("GET", "/query?query=up", nil).fails(401, "unauthorized")
	script.bearer = acme // an ingest key does not read
	script.do("GET", "/query?query=up", nil).fails(401, "unauthorized")
	require.Equal(t, 401, h.write(token, sample(h.now(), 1, "__name__", "up")).code, "an API token does not write")
}

func TestRemoteWriteAnswers(t *testing.T) {
	h, owner := ready(t)
	_, key := newKey(owner, "k", nil)
	const path, kind = "/api/v1/write", "application/x-protobuf"
	require.Equal(t, 401, h.request(path, "", kind, nil).code)
	require.Equal(t, 401, h.request(path, "kz_ing_wrong", kind, nil).code)
	require.Equal(t, 415, h.request(path, key, "application/x-protobuf;proto=io.prometheus.write.v2.Request", nil).code)
	require.Equal(t, 400, h.request(path, key, kind, []byte("not a request"), "Content-Encoding", "snappy").code)
	require.Equal(t, 400, h.request(path, key, kind, nil, "Content-Encoding", "br").code)
	require.Equal(t, 413, h.request(path, key, kind, make([]byte, 17<<20)).code)
	res := h.write(key, sample(h.now().Add(time.Hour), 1, "__name__", "up"), sample(h.now(), 1, "job", "no name"))
	require.Equal(t, 400, res.code)
	require.Contains(t, res.text, "2 points were refused (labels: 1, too_new: 1)")

	at := h.now()
	require.Equal(t, 204, h.write(key, sample(at, 1, "__name__", "up")).code)
	require.Equal(t, 204, h.write(key, sample(at, 1, "__name__", "up")).code, "a repeated request is fine")

	// More series than allowed: the old ones keep working.
	var many []prompb.TimeSeries
	for i := range 1100 {
		many = append(many, sample(h.now(), 1, "__name__", "m", "i", strconv.Itoa(i)))
	}
	res = h.write(key, many...)
	require.Equal(t, 400, res.code)
	require.Contains(t, res.text, "series_limit")
	h.wait(time.Second)
	require.Equal(t, 204, h.write(key, sample(h.now(), 5, "__name__", "up")).code)
}

func otlpRequest(at time.Time) pmetricotlp.ExportRequest {
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()
	rm.Resource().Attributes().PutStr("service.name", "api")
	x := rm.ScopeMetrics().AppendEmpty().Metrics().AppendEmpty()
	x.SetName("queue.size")
	p := x.SetEmptyGauge().DataPoints().AppendEmpty()
	p.SetTimestamp(pcommon.NewTimestampFromTime(at))
	p.SetIntValue(42)
	return pmetricotlp.NewExportRequestFromMetrics(md)
}

func TestOTLP(t *testing.T) {
	h, owner := ready(t)
	_, key := newKey(owner, "k", nil)
	const path = "/otlp/v1/metrics"
	raw, err := otlpRequest(h.now()).MarshalProto()
	require.NoError(t, err)
	require.Equal(t, 401, h.request(path, "nope", "application/x-protobuf", raw).code)
	require.Equal(t, 415, h.request(path, key, "text/plain", raw).code)
	require.Equal(t, 400, h.request(path, key, "application/json", raw).code)
	require.Equal(t, 200, h.request(path, key, "application/x-protobuf", raw).code)
	require.Equal(t, map[string]string{"api": "42"}, values(owner, "queue_size", "job"))

	raw, err = otlpRequest(h.now().Add(-48 * time.Hour)).MarshalJSON()
	require.NoError(t, err)
	res := h.request(path, key, "application/json", raw)
	require.Equal(t, 200, res.code)
	require.Equal(t, "1", res.at("partialSuccess", "rejectedDataPoints"))
	require.Equal(t, "too_old: 1", res.at("partialSuccess", "errorMessage"))

	// The same over gRPC.
	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // a local test listener
	require.NoError(t, err)
	srv := h.deps.Ingest.GRPC()
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()
	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	client := pmetricotlp.NewGRPCClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	_, err = client.Export(ctx, otlpRequest(h.now()))
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	h.wait(2 * time.Minute) // the address of a sender is saved once a minute
	_, err = client.Export(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+key), otlpRequest(h.now()))
	require.NoError(t, err)
	require.Equal(t, map[string]string{"api": "42"}, values(owner, "queue_size", "job"))
	require.Equal(t, "127.0.0.1", items(owner.ok("GET", "/orgs/acme/ingest-keys", nil))[0]["lastUsedIp"], "seen by gRPC")
}

func TestQueries(t *testing.T) {
	h, owner := ready(t)
	_, key := newKey(owner, "k", nil)
	const prom = "/orgs/acme/prom/api/v1"
	start := h.now().Add(-10 * time.Minute).Truncate(time.Minute)
	for i := range 10 {
		at := start.Add(time.Duration(i) * time.Minute)
		require.Equal(t, 204, h.write(key, sample(at, float64(i*60), "__name__", "x_bytes_total", "job", "api")).code)
	}
	ask := func(query string, extra ...string) result {
		q := url.Values{"query": {query}, "start": {strconv.FormatInt(start.Unix(), 10)}, "end": {start.Add(9 * time.Minute).Format(time.RFC3339)}, "step": {"60"}}
		for i := 0; i < len(extra); i += 2 {
			q.Set(extra[i], extra[i+1])
		}
		return owner.do("GET", prom+"/query_range?"+q.Encode(), nil)
	}
	res := ask("rate(x_bytes_total[3m])")
	require.Equal(t, 200, res.code, res.text)
	require.Equal(t, "matrix", res.at("data", "resultType"))
	require.Equal(t, "bytes_rate", res.at("kazami", "unit"))
	require.Empty(t, res.at("kazami", "warnings"))
	points := res.at("data", "result").([]any)[0].(m)["values"].([]any)
	require.Equal(t, "1", points[len(points)-1].([]any)[1])

	code := func(r result) any { return r.at("kazami", "warnings").([]any)[0].(m)["code"] }
	require.Equal(t, "windowSmall", code(ask("rate(x_bytes_total[30s])")))
	empty := ask(`x_bytes_total / y{job="none"}`)
	require.Equal(t, "noMatch", code(empty))
	require.Contains(t, empty.text, `y{job=\"none\"}`)

	bad := ask("sum(x_bytes_total").fails(400, "bad_query")
	require.NotNil(t, bad.at("error", "position"))
	require.EqualValues(t, 12, ask(`{job="й😀"} by`).fails(400, "bad_query").at("error", "position"), "in UTF-16 units")
	ask("up", "step", "0.5").fails(422, "validation_failed")
	ask("").fails(422, "validation_failed")
	ask("up", "step", "0").fails(422, "validation_failed")
	ask("up", "step", "0.01").fails(422, "validation_failed")
	ask("up", "start", "yesterday").fails(422, "validation_failed")

	require.Equal(t, "sum(x)", owner.ok("GET", prom+"/format_query?query="+url.QueryEscape("sum ( x )"), nil).at("data"))
	require.Equal(t, "scalar", owner.ok("GET", prom+"/parse_query?query=1", nil).at("data", "type"))
	require.Equal(t, []any{"__name__", "job"}, owner.ok("GET", prom+"/labels", nil).at("data"))
	require.Equal(t, "Is it alive", owner.ok("GET", prom+"/metadata?metric=up", nil).at("data").(m)["up"].([]any)[0].(m)["help"])
	line := find(t, items(owner.ok("GET", "/orgs/acme/metrics/catalog", nil)), "name", "x_bytes_total")
	require.Equal(t, "counter", line["type"])
	require.Equal(t, "bytes_counter", line["unit"])
	owner.do("GET", prom+"/series", nil).fails(422, "validation_failed")

	instance := h.client().ok("GET", "/instance", nil)
	require.Equal(t, m{
		"remoteWrite": "https://hub.example.com/api/v1/write", "agentImage": "kazami-agent:dev", "agentChart": "deploy/helm/kazami-agent", "chartVersion": "", "agentManifest": "deploy/kubernetes/agent.yaml", "otlpHttp": "https://hub.example.com/otlp", "otlpGrpc": "hub.example.com:4317", "syslog": "hub.example.com:514", "pin": "",
	}, instance.at("endpoints"))
}

func TestRetentionSettings(t *testing.T) {
	h, owner := ready(t)
	const path = "/orgs/acme/settings/retention"
	r := owner.ok("GET", path, nil)
	require.EqualValues(t, 30, r.at("metrics"))
	owner.do("PATCH", path, m{"metrics": 0}).fails(422, "validation_failed")
	owner.do("PATCH", path, m{"metrics": 7}).fails(422, "confirm_required")
	require.Equal(t, 412, owner.do("PATCH", path, m{"metrics": 90}, "If-Match", "99").code)
	owner.ok("PATCH", path, m{"metrics": 90}) // longer needs no confirmation
	require.EqualValues(t, 7, owner.ok("PATCH", path, m{"metrics": 7, "confirm": true}).at("metrics"))
	require.Contains(t, owner.ok("GET", "/orgs/acme/audit", nil).text, "retentionChanged")

	// A new organization thins old metrics out. Beginning earlier deletes original points.
	require.Equal(t, m{"enabled": true, "afterDays": 7.0, "step": "5m"}, r.at("downsample"))
	owner.do("PATCH", path, m{"downsample": m{"afterDays": 2}}).fails(422, "validation_failed")
	owner.do("PATCH", path, m{"downsample": m{"step": "1d"}}).fails(422, "validation_failed")
	owner.do("PATCH", path, m{"downsample": m{"afterDays": 3}}).fails(422, "confirm_required")
	owner.ok("PATCH", path, m{"downsample": m{"enabled": false, "afterDays": 3}, "metrics": 30})
	owner.do("PATCH", path, m{"downsample": m{"enabled": true}}).fails(422, "confirm_required")
	require.Equal(t, m{"enabled": true, "afterDays": 3.0, "step": "1h"},
		owner.ok("PATCH", path, m{"downsample": m{"enabled": true, "step": "1h"}, "confirm": true}).at("downsample"))
	owner.ok("PATCH", path, m{"metrics": 7, "confirm": true})

	shop := newProject(owner, "Shop")
	id, key := newKey(owner, "k", shop)
	require.Equal(t, 204, h.write(key, sample(h.now(), 1, "__name__", "up")).code)
	usage := owner.ok("GET", "/orgs/acme/projects/"+shop+"/usage", nil)
	require.EqualValues(t, 1, usage.at("series"))
	require.EqualValues(t, 1, usage.at("keys"))
	require.EqualValues(t, 7, usage.at("retentionDays"))
	require.Positive(t, usage.at("metricsBytes"))
	require.Positive(t, owner.ok("GET", path, nil).at("metricsBytes"))

	// The project has its own term, and the organization no longer matters.
	owner.ok("PATCH", "/orgs/acme/projects/"+shop, m{"retentionDays": 30})
	owner.do("PATCH", "/orgs/acme/projects/"+shop, m{"retentionDays": 14}).fails(422, "confirm_required")
	owner.do("PATCH", "/orgs/acme/projects/"+shop, m{"retentionDays": 0}).fails(422, "confirm_required")
	require.EqualValues(t, 30, owner.ok("GET", "/orgs/acme/projects/"+shop+"/usage", nil).at("retentionDays"))

	// The data of a deleted project disappears, its keys keep working without a project.
	h.jobs.Wait()
	data := filepath.Join(filepath.Dir(h.path), "data")
	before, err := filepath.Glob(filepath.Join(data, "*", "*"))
	require.NoError(t, err)
	require.Len(t, before, 1)
	owner.ok("DELETE", "/orgs/acme/projects/"+shop, m{"name": "Shop"})
	h.jobs.Wait()
	require.NoDirExists(t, before[0])
	h.wait(10 * time.Second)
	require.Empty(t, values(owner, "up", "project"))
	require.Equal(t, 204, h.write(key, sample(h.now(), 2, "__name__", "up")).code)
	h.wait(10 * time.Second)
	require.Equal(t, map[string]string{"": "2"}, values(owner, "up", "project"))
	require.Nil(t, find(t, items(owner.ok("GET", "/orgs/acme/ingest-keys", nil)), "id", id)["project"])
}

// A project whose files are damaged does not hide the others.
func TestBrokenStoreIsReported(t *testing.T) {
	h, owner := ready(t)
	shop, lab := newProject(owner, "Shop"), newProject(owner, "Lab")
	_, shopKey := newKey(owner, "shop", shop)
	_, labKey := newKey(owner, "lab", lab)
	require.Equal(t, 204, h.write(shopKey, sample(h.now(), 1, "__name__", "up")).code)
	org := h.value("SELECT id FROM orgs")
	dir := filepath.Join(filepath.Dir(h.path), "data", org, h.value("SELECT store_id FROM projects WHERE name = 'Lab'"), "metrics")
	require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
	require.NoError(t, os.WriteFile(dir, nil, 0o600)) // a file where a directory must be

	res := owner.ok("GET", "/orgs/acme/prom/api/v1/query?query=up", nil)
	require.Len(t, res.at("data", "result"), 1)
	raw, err := json.Marshal(res.at("kazami", "warnings"))
	require.NoError(t, err)
	require.JSONEq(t, `[{"code":"projectUnavailable","detail":"Lab"}]`, string(raw))
	late := h.write(labKey, sample(h.now(), 1, "__name__", "up"))
	require.Equal(t, 503, late.code, "the sender keeps its data")
	require.NotEmpty(t, late.header.Get("Retry-After"))

	h.evaluate()
	alert := find(t, items(owner.ok("GET", "/orgs/acme/alerts", nil)), "rule", "hub-store")
	require.Equal(t, lab, alert["project"])
}
