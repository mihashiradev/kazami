package scrape

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/agent/exporter"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// fakes are exporters without programs.
type fakes struct {
	types []string
	used  map[string][]exporter.Target
	raw   string
	err   error
}

func (f *fakes) Types() []string                                 { return f.types }
func (f *fakes) Use(name, source string, list []exporter.Target) { f.used[name+"/"+source] = list }
func (f *fakes) Read(context.Context, string, exporter.Target, int64) ([]byte, error) {
	return []byte(f.raw), f.err
}

func TestDatabase(t *testing.T) {
	m, c := setup(t)
	f := &fakes{types: []string{"postgres"}, used: map[string][]exporter.Target{}, raw: "# TYPE pg_up gauge\npg_up 1\npg_locks_count{datname=\"shop\"} 3\n"}
	c.Exporters = f
	c.Secret = func(name string) (string, error) {
		if name != "pg" {
			return "", errors.New("no file")
		}
		return "from-file", nil
	}
	m.boxes = append(m.boxes, box("db", "running", "127.0.0.1", nil))
	require.Equal(t, []string{"nginx", "postgres"}, c.Types())

	at := &agentproto.ScrapeTarget{Url: "postgres://db:5432/shop", Container: "db", Type: "postgres", Username: "kazami", Secret: "pw"}
	res := c.try(t, at)
	require.Empty(t, res.GetCode())
	require.EqualValues(t, 2, res.GetSamples())
	require.Equal(t, []exporter.Target{{Addr: "127.0.0.1:5432", User: "kazami", Password: "pw", Database: "shop"}}, f.used["postgres/s1"])
	require.InDelta(t, 1, m.series["s1/up/db"], 0)
	require.InDelta(t, 3, m.series["s1/pg_locks_count/db"], 0)
	require.Equal(t, "db:5432", m.labels["s1/pg_locks_count/db"]["instance"])

	at = &agentproto.ScrapeTarget{Url: "postgres://127.0.0.1/shop", Type: "postgres", Username: "kazami", SecretFile: "pg", Tls: true}
	require.Empty(t, c.try(t, at).GetCode())
	require.Equal(t, exporter.Target{Addr: "127.0.0.1:5432", User: "kazami", Password: "from-file", Database: "shop", TLS: true}, f.used["postgres/s1"][0])

	// A part of the metrics comes with the reason why there is no more.
	f.err = exporter.ErrGrant
	require.Equal(t, agentproto.ScrapeGrant, c.try(t, at).GetCode())
	require.InDelta(t, 1, m.series["s1/up"], 0)

	f.raw, f.err = "", exporter.ErrPassword
	require.Equal(t, agentproto.ScrapePassword, c.try(t, at).GetCode())
	require.InDelta(t, 0, m.series["s1/up"], 0)
	require.InDelta(t, 0, m.series["s1/pg_up"], 0)

	// The exporter never gets an address that the owner has not allowed.
	f.used = map[string][]exporter.Target{}
	require.Equal(t, agentproto.ScrapeForbidden, c.try(t, &agentproto.ScrapeTarget{Url: "postgres://192.0.2.1/shop", Type: "postgres"}).GetCode())
	require.Empty(t, f.used)
	require.Equal(t, agentproto.ScrapeSecret, c.try(t, &agentproto.ScrapeTarget{Url: "postgres://127.0.0.1/shop", Type: "postgres", SecretFile: "other"}).GetCode())
	res = c.try(t, &agentproto.ScrapeTarget{Url: "mysql://127.0.0.1", Type: "mysql"})
	require.Equal(t, agentproto.ScrapeExporter, res.GetCode())
	require.True(t, slices.Contains([]string{"missing", "kernel"}, res.GetDetail()))
}

// A stopped container has no address, but the rule of its type still has to see that it is down.
func TestStoppedDatabase(t *testing.T) {
	m, c := setup(t)
	f := &fakes{types: []string{"redis"}, used: map[string][]exporter.Target{}, raw: "redis_up 1\n"}
	c.Exporters = f
	m.boxes = append(m.boxes, box("cache", "running", "127.0.0.1", nil))
	at := &agentproto.ScrapeTarget{Url: "redis://cache:6379", Container: "cache", Type: "redis"}
	require.Empty(t, c.try(t, at).GetCode())
	was := m.labels["s1/redis_up/cache"]
	m.boxes[0].Summary.State = "exited"
	require.Equal(t, agentproto.ScrapeStopped, c.try(t, at).GetCode())
	require.InDelta(t, 0, m.series["s1/redis_up/cache"], 0)
	require.Equal(t, was, m.labels["s1/redis_up/cache"])

	c.forget(at)
	require.Len(t, f.used["redis/s1"], 1, "it is still wanted")
	c.Apply(nil)
	c.forget(at)
	require.Empty(t, f.used["redis/s1"])
}

func TestNginx(t *testing.T) {
	m, c := setup(t)
	page := "Active connections: 291 \nserver accepts handled requests\n 16630948 16630940 31070465 \nReading: 6 Writing: 179 Waiting: 106 \n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(page)) }))
	t.Cleanup(srv.Close)
	at := &agentproto.ScrapeTarget{Url: srv.URL + "/kazami_status", Type: "nginx"}
	require.Empty(t, c.try(t, at).GetCode())
	for name, v := range map[string]float64{
		"up": 1, "nginx_up": 1, "nginx_connections_active": 291, "nginx_connections_accepted": 16630948, "nginx_connections_handled": 16630940,
		"nginx_http_requests_total": 31070465, "nginx_connections_reading": 6, "nginx_connections_writing": 179, "nginx_connections_waiting": 106,
	} {
		require.InDelta(t, v, m.series["s1/"+name], 0, name)
	}
	page = strings.Repeat("<html>", 3)
	require.Equal(t, agentproto.ScrapeFormat, c.try(t, at).GetCode())
	require.InDelta(t, 0, m.series["s1/nginx_up"], 0)
}
