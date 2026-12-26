package scrape

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/snappy"

	"github.com/mihashiradev/kazami/agent/exporter"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Exporters read databases.
type Exporters interface {
	Types() []string
	Use(name, source string, list []exporter.Target)
	Read(ctx context.Context, name string, t exporter.Target, limit int64) ([]byte, error)
}

// kind is a program whose metrics have to be asked for in its own way.
type kind struct {
	port string
	up   string // the metric that tells whether it answers
}

const plainText = "text/plain; version=0.0.4"

var kinds = map[string]kind{
	agentproto.TypePostgres: {"5432", "pg_up"},
	agentproto.TypeMySQL:    {"3306", "mysql_up"},
	agentproto.TypeRedis:    {"6379", "redis_up"},
	agentproto.TypeNginx:    {"80", "nginx_up"},
}

// Types lists programs that can be read here without an exporter of their own.
func (c *Collector) Types() []string {
	out := []string{agentproto.TypeNginx}
	if c.Exporters != nil {
		out = append(out, c.Exporters.Types()...)
	}
	return out
}

// isDatabase reports whether an exporter reads the target.
func isDatabase(t *agentproto.ScrapeTarget) bool {
	return t.GetType() != "" && t.GetType() != agentproto.TypeNginx
}

// databases gives the exporter all addresses of a target at once: it starts again after every change.
// An address that is not known now keeps its former place, or the exporter would start again for it.
func (c *Collector) databases(ctx context.Context, t *agentproto.ScrapeTarget, places []place) error {
	if c.Exporters == nil || !slices.Contains(c.Exporters.Types(), t.GetType()) {
		detail := "missing"
		if !exporter.Supported() {
			detail = "kernel"
		}
		return &failure{agentproto.ScrapeExporter, detail}
	}
	secret, err := c.secret(t)
	if err != nil {
		return err
	}
	u, err := url.Parse(t.GetUrl())
	if err != nil {
		return &failure{code: agentproto.ScrapeFailed}
	}
	var list []exporter.Target
	for i := range places {
		p := &places[i]
		addr, err := c.resolve(ctx, u, *p)
		if err != nil {
			p.err = err
			continue
		}
		p.database = exporter.Target{Addr: addr, User: t.GetUsername(), Password: secret, Database: strings.TrimPrefix(u.Path, "/"), TLS: t.GetTls()}
		list = append(list, p.database)
	}
	if len(list) > 0 {
		c.Exporters.Use(t.GetType(), t.GetId(), list)
	}
	return nil
}

// nobody tells that a program does not answer when there is not even an address to ask, or its rule
// would not see it: a stopped container has no address.
func (c *Collector) nobody(t *agentproto.ScrapeTarget, places []place, at time.Time) {
	k, ok := kinds[t.GetType()]
	if !ok {
		return
	}
	c.mu.Lock()
	last := c.last[t.GetId()]
	if len(places) > 0 {
		c.last[t.GetId()] = places
	}
	c.mu.Unlock()
	if len(places) > 0 {
		return
	}
	if u, err := url.Parse(t.GetUrl()); err == nil && len(last) == 0 {
		last = []place{{labels: wire.Labels("job", t.GetName(), "instance", t.GetContainer()+":"+portOf(u))}}
	}
	for _, p := range last {
		c.Push(t.GetId(), snappy.Encode(nil, wire.Metrics(at.UnixMilli(), p.labels, []wire.Sample{{Name: "up"}, {Name: k.up}}, nil)))
	}
}

// forget lets the exporter know that a target is not read any more. A changed target is still wanted.
func (c *Collector) forget(t *agentproto.ScrapeTarget) {
	c.mu.Lock()
	wanted := slices.ContainsFunc(c.want, func(one *agentproto.ScrapeTarget) bool {
		return one.GetId() == t.GetId() && one.GetType() == t.GetType()
	})
	if !wanted {
		delete(c.last, t.GetId())
	}
	c.mu.Unlock()
	if !wanted && isDatabase(t) && c.Exporters != nil {
		c.Exporters.Use(t.GetType(), t.GetId(), nil)
	}
}

// resolve finds the address of a database and checks that it may be read. An exporter gets only
// addresses, so that a name cannot lead it anywhere else later.
func (c *Collector) resolve(ctx context.Context, u *url.URL, p place) (string, error) {
	host, port := u.Hostname(), portOf(u)
	if p.dial != "" {
		host, port, _ = net.SplitHostPort(p.dial)
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	list, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return "", explain(err)
	}
	slices.SortStableFunc(list, func(a, b netip.Addr) int { return a.Unmap().BitLen() - b.Unmap().BitLen() }) // IPv4 goes first
	nets := c.local()
	for _, a := range list {
		if c.allowed(a.Unmap(), p, nets) == nil {
			return net.JoinHostPort(a.Unmap().String(), port), nil
		}
	}
	return "", explain(errForbidden)
}

// secret returns the password of a target: the hub keeps it, or it is in a file of the machine.
func (c *Collector) secret(t *agentproto.ScrapeTarget) (string, error) {
	if t.GetSecretFile() == "" {
		return t.GetSecret(), nil
	}
	if c.Secret == nil {
		return "", &failure{code: agentproto.ScrapeSecret}
	}
	text, err := c.Secret(t.GetSecretFile())
	if err != nil {
		c.Log.Warn("the file with the password cannot be read", "program", t.GetName(), "error", err)
		return "", &failure{code: agentproto.ScrapeSecret}
	}
	return text, nil
}

// exported are the errors of exporters as codes.
var exported = []struct {
	err  error
	code failure
}{
	{exporter.ErrKernel, failure{agentproto.ScrapeExporter, "kernel"}},
	{exporter.ErrMissing, failure{agentproto.ScrapeExporter, "missing"}},
	{exporter.ErrDown, failure{code: agentproto.ScrapeExporter}},
	{exporter.ErrPassword, failure{code: agentproto.ScrapePassword}},
	{exporter.ErrGrant, failure{code: agentproto.ScrapeGrant}},
	{exporter.ErrDenied, failure{code: agentproto.ScrapeDenied}},
	{exporter.ErrDatabase, failure{code: agentproto.ScrapeDatabase}},
	{exporter.ErrFull, failure{code: agentproto.ScrapeFull}},
	{exporter.ErrTLS, failure{code: agentproto.ScrapeTLS}},
	{exporter.ErrTimeout, failure{code: agentproto.ScrapeTimeout}},
	{exporter.ErrRefused, failure{code: agentproto.ScrapeRefused}},
	{exporter.ErrTooBig, failure{agentproto.ScrapeTooBig, fmt.Sprint(maxAnswer >> 20)}},
}

// ask reads a database. There may be metrics and an error at once.
func (c *Collector) ask(ctx context.Context, t *agentproto.ScrapeTarget, p place) ([]byte, error) {
	if p.err != nil {
		return nil, p.err
	}
	raw, err := c.Exporters.Read(ctx, t.GetType(), p.database, maxAnswer)
	if err == nil {
		return raw, nil
	}
	c.Log.Debug("a database cannot be read", "program", t.GetName(), "error", err)
	for _, e := range exported {
		if errors.Is(err, e.err) {
			return raw, &e.code
		}
	}
	return raw, &failure{code: agentproto.ScrapeFailed}
}

var stubStatus = regexp.MustCompile(`^Active connections:\s*(\d+)\s+server accepts handled requests\s+(\d+)\s+(\d+)\s+(\d+)\s+Reading:\s*(\d+)\s+Writing:\s*(\d+)\s+Waiting:\s*(\d+)\s*$`)

// nginxMetrics turns the page stub_status into metrics with the names of nginx-prometheus-exporter.
func nginxMetrics(page []byte) ([]byte, error) {
	m := stubStatus.FindSubmatch(bytes.TrimSpace(page))
	if m == nil {
		return nil, &failure{code: agentproto.ScrapeFormat}
	}
	var b bytes.Buffer
	for i, one := range []struct{ name, kind, help string }{
		{"nginx_connections_active", "gauge", "Active client connections"},
		{"nginx_connections_accepted", "counter", "Accepted client connections"},
		{"nginx_connections_handled", "counter", "Handled client connections"},
		{"nginx_http_requests_total", "counter", "Total http requests"},
		{"nginx_connections_reading", "gauge", "Connections where NGINX is reading the request header"},
		{"nginx_connections_writing", "gauge", "Connections where NGINX is writing the response back to the client"},
		{"nginx_connections_waiting", "gauge", "Idle client connections"},
	} {
		fmt.Fprintf(&b, "# HELP %[1]s %[2]s\n# TYPE %[1]s %[3]s\n%[1]s %[4]s\n", one.name, one.help, one.kind, m[i+1])
	}
	b.WriteString("# HELP nginx_up Status of the last metric scrape\n# TYPE nginx_up gauge\nnginx_up 1\n")
	return b.Bytes(), nil
}

// timeoutOf is for how long a target may answer.
func timeoutOf(t *agentproto.ScrapeTarget) time.Duration {
	return min(max(time.Duration(t.GetTimeoutS())*time.Second, time.Second), time.Minute)
}
