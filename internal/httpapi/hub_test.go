package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/llm/llmtest"
	"github.com/mihashiradev/kazami/internal/mail/mailtest"
	"github.com/mihashiradev/kazami/internal/platform/diskusage"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/service/account"
	"github.com/mihashiradev/kazami/internal/service/ai"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/checks"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/dashboards"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/instance"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/notify"
	"github.com/mihashiradev/kazami/internal/service/org"
	"github.com/mihashiradev/kazami/internal/service/search"
	"github.com/mihashiradev/kazami/internal/service/setup"
	"github.com/mihashiradev/kazami/internal/service/sources"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/vlog"
)

const (
	ownerEmail    = "owner@example.com"
	ownerPassword = "correct horse battery"
)

// hub is a whole hub without a listener: a temporary database, a movable clock and a fake mail server.
type hub struct {
	t     *testing.T
	path  string
	h     http.Handler
	deps  Deps
	mail  *mailtest.Server
	llm   *llmtest.Server
	log   *lockedBuffer
	jobs  background
	mu    sync.Mutex
	shift time.Duration
	full  uint64 // percent of the disk that is used: tests do not depend on the disk of the machine
}

// background is the work a hub does on its own. Unlike sync.WaitGroup it may get more while a test waits.
type background struct {
	mu      sync.Mutex
	running int
}

func (b *background) Go(fn func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running++
	go func() {
		defer func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.running--
		}()
		fn()
	}()
}

func (b *background) Wait() {
	for {
		b.mu.Lock()
		n := b.running
		b.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func (h *hub) disk(string) (diskusage.Usage, error) {
	return diskusage.Usage{Total: 100, Free: 100 - h.full}, nil
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (h *hub) now() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return time.Now().Add(h.shift)
}

func (h *hub) wait(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.shift += d
}

func page(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ui") }

func TestMain(m *testing.M) {
	flag.Parse() // before the settings of the engine, which are flags too
	if err := vlog.Setup(slog.New(slog.DiscardHandler), 0); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// newHub starts an unconfigured hub.
func newHub(t *testing.T, change ...func(*Deps)) *hub {
	t.Helper()
	path := filepath.Join(t.TempDir(), "meta.db")
	store, err := meta.Open(t.Context(), path)
	require.NoError(t, err)
	keys, err := crypto.Derive(bytes.Repeat([]byte{7}, 32))
	require.NoError(t, err)
	require.NoError(t, store.BindKey(t.Context(), keys))

	h := &hub{t: t, path: path, log: &lockedBuffer{}, mail: mailtest.New(t), llm: llmtest.New(t, nil)}
	t.Cleanup(func() {
		h.jobs.Wait()
		require.NoError(t, h.deps.Stores.Close(context.Background()))
		if t.Failed() {
			t.Log(h.log.String())
		}
		_ = store.Close(context.Background()) // a test may have closed it already
	})
	c := &core.Core{
		Store: store, Keys: keys, Now: h.now, PublicURL: &url.URL{Scheme: "https", Host: "hub.example.com"},
		Log: slog.New(slog.NewJSONHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Net: safenet.Net{AllowLoopback: true, Timeout: 5 * time.Second},
		Go: func(_ string, job func(context.Context) error) {
			h.jobs.Go(func() { _ = job(context.Background()) })
		},
	}
	c.Stores = manager.New(manager.Options{
		Dir: filepath.Dir(path), Log: c.Log, Now: h.now, Retention: core.RetentionOf(store), ProjectSeries: 1000, OrgSeries: 2000,
	})
	a := auth.New(c)
	engine := logs.NewEngine()
	tel, bus := telemetry.New(c, engine, 0), live.New()
	hs := hosts.New(c, tel, bus)
	var al *alerts.Service
	ch := checks.New(c, bus, func(org string) { al.Hurry(org) })
	in := ingest.New(c, ingest.Options{Registry: prometheus.NewRegistry(), Hosts: hs, Checks: ch, Logs: engine, Bus: bus, Meter: tel.Meter})
	ns := notify.New(c, bus)
	al = alerts.New(c, alerts.Options{Telemetry: tel, Notify: ns, Bus: bus, Registry: prometheus.NewRegistry(), Dir: filepath.Dir(path), Disk: h.disk, Refusals: in.Refusals, Lines: in.Watch, Cause: hs.Cause})
	ds := dashboards.New(c, tel, bus)
	find := search.New(c, al, ds, hs, ch)
	h.deps = Deps{
		Dashboards: ds, Search: find, AI: ai.New(c, ai.Options{Telemetry: tel, Hosts: hs, Alerts: al, Checks: ch, Search: find, Endpoint: h.llm.URL}),
		Core: c, UI: http.HandlerFunc(page), Ready: store.Ping, TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
		Setup: setup.New(c, a), Auth: a, Instance: instance.New(c, instance.Options{Dir: filepath.Dir(path), Disk: h.disk, ChecksSwitched: func(ctx context.Context, on bool, lang i18n.Lang) error {
			if err := ch.Switched(ctx); err != nil || on {
				return err
			}
			return h.deps.Alerts.EndChecks(ctx, lang)
		}, ClustersSwitched: func(ctx context.Context, on bool, lang i18n.Lang) error {
			if on {
				return nil
			}
			return h.deps.Alerts.EndClusters(ctx, lang)
		}}), Account: account.New(c, a), Org: org.New(c, in),
		Alerts: al, Notify: ns, Hosts: hs, Checks: ch, AgentImage: "kazami-agent:dev", Ingest: in, Sources: sources.New(c, in, bus), Telemetry: tel, Live: bus, OTLPGRPCAddr: ":4317", SyslogAddr: ":514",
	}
	for _, fn := range change {
		fn(&h.deps)
	}
	require.NoError(t, h.deps.Setup.Start(t.Context()))
	h.h = New(h.deps)
	return h
}

func sqlExec(h *hub, query string) (sql.Result, error) {
	raw, err := sql.Open("sqlite", h.path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = raw.Close() }()
	return raw.ExecContext(h.t.Context(), query)
}

// value reads one text directly from the database.
func (h *hub) value(query string) string {
	h.t.Helper()
	raw, err := sql.Open("sqlite", h.path)
	require.NoError(h.t, err)
	defer func() { _ = raw.Close() }()
	var v string
	require.NoError(h.t, raw.QueryRowContext(h.t.Context(), query).Scan(&v))
	return v
}

type m = map[string]any

func setupInput() m {
	return m{
		"org":   m{"name": "Acme", "slug": "acme", "timezone": "Europe/Kyiv", "timeFormat": "24"},
		"owner": m{"name": "Olha", "email": ownerEmail, "password": ownerPassword, "lang": "uk"},
	}
}

// mailOn connects the fake mail server.
func (h *hub) mailOn(b *client) {
	b.ok("PATCH", "/orgs/acme/settings/mail", m{"enabled": true, "host": "127.0.0.1", "port": h.mail.Port, "security": "none", "from": "kazami@example.com"})
}

// ready is a configured hub and the browser of its owner.
func ready(t *testing.T, change ...func(*Deps)) (*hub, *client) {
	t.Helper()
	h := newHub(t, change...)
	b := h.client()
	b.ok("POST", "/setup/verify", m{"code": h.setupCode()})
	res := b.do("POST", "/setup/apply", setupInput())
	require.Equal(t, 200, res.code, res.text)
	require.Contains(t, res.text, `"type":"done"`)
	b.signedIn()
	h.mailOn(b)
	return h, b
}

func (h *hub) setupCode() string {
	code, err := h.deps.Setup.NewCode(h.t.Context())
	require.NoError(h.t, err)
	return code
}

// client is a browser with cookies, or a script with a token.
type client struct {
	h       *hub
	ip      string
	csrf    string
	bearer  string
	cookies map[string]*http.Cookie
}

func (h *hub) client() *client {
	return &client{h: h, ip: "203.0.113.5", cookies: map[string]*http.Cookie{}}
}

type result struct {
	t       *testing.T
	code    int
	text    string
	header  http.Header
	cookies []*http.Cookie
}

func (r result) json() m {
	r.t.Helper()
	var v m
	require.NoError(r.t, json.Unmarshal([]byte(r.text), &v), r.text)
	return v
}

// at reads a nested value: at("error", "code").
func (r result) at(path ...string) any {
	r.t.Helper()
	var v any = r.json()
	for _, key := range path {
		obj, ok := v.(m)
		require.True(r.t, ok, "%v in %s", path, r.text)
		v = obj[key]
	}
	return v
}

func (r result) fails(code int, name string) result {
	r.t.Helper()
	require.Equal(r.t, code, r.code, r.text)
	require.Equal(r.t, name, r.at("error", "code"), r.text)
	return r
}

func (c *client) do(method, path string, body any, headers ...string) result {
	c.h.t.Helper()
	var in io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(c.h.t, err)
		in = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "https://hub.example.com/api/v1"+path, in)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.csrf != "" {
		req.Header.Set(headerCSRF, c.csrf)
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return c.send(req, func(*http.Cookie) bool { return true })
}

// open follows a link to a page of the hub.
func (c *client) open(path string) result {
	c.h.t.Helper()
	return c.send(httptest.NewRequest("GET", "https://hub.example.com"+path, nil), func(k *http.Cookie) bool { return k.SameSite != http.SameSiteStrictMode })
}

// post sends a form from another site.
func (c *client) post(path string, form url.Values) result {
	c.h.t.Helper()
	req := httptest.NewRequest("POST", "https://hub.example.com"+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://idp.example.com")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	return c.send(req, func(k *http.Cookie) bool { return k.SameSite == http.SameSiteNoneMode })
}

func (c *client) send(req *http.Request, allowed func(*http.Cookie) bool) result {
	c.h.t.Helper()
	req.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(c.ip), 40000).String()
	for _, k := range c.cookies {
		if strings.HasPrefix(req.URL.Path, k.Path) && allowed(k) {
			req.AddCookie(k)
		}
	}
	rec := httptest.NewRecorder()
	c.h.h.ServeHTTP(rec, req)
	res := rec.Result()
	defer func() { _ = res.Body.Close() }()
	for _, k := range res.Cookies() {
		if k.MaxAge < 0 {
			delete(c.cookies, k.Name)
		} else {
			c.cookies[k.Name] = k
		}
	}
	return result{t: c.h.t, code: rec.Code, text: rec.Body.String(), header: rec.Header(), cookies: res.Cookies()}
}

func (c *client) ok(method, path string, body any, headers ...string) result {
	c.h.t.Helper()
	res := c.do(method, path, body, headers...)
	require.Less(c.h.t, res.code, 300, "%s %s: %s", method, path, res.text)
	return res
}

// signedIn takes the CSRF token as the UI does and returns the profile.
func (c *client) signedIn() m {
	c.h.t.Helper()
	me := c.ok("GET", "/me", nil)
	c.csrf = me.at("csrfToken").(string)
	return me.json()
}

func (c *client) login(email, password string) *client {
	c.h.t.Helper()
	res := c.ok("POST", "/auth/login", m{"email": email, "password": password})
	require.Equal(c.h.t, false, res.at("mfaRequired"))
	c.signedIn()
	return c
}
