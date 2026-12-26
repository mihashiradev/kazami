// Package probes asks sites and other addresses whether they answer, for the hub: the machine sees
// what the hub does not. What to ask comes from the hub; which addresses may be asked at all is
// decided on the machine.
package probes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/probe"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	maxChecks = 200
	atOnce    = 16
	// maxKept is for how long results wait for a hub that is away: ten checks for four hours.
	maxKept     = 5000
	dialTimeout = 5 * time.Second

	minInterval, maxInterval = 5 * time.Second, 5 * time.Minute
)

var errForbidden = errors.New("the address is not allowed")

// Collector makes the checks of the hub.
type Collector struct {
	allow   []netip.Prefix
	changed func()
	log     *slog.Logger
	local   func() []netip.Prefix // tests replace it
	runner  *probe.Runner
	news    chan struct{}

	mu   sync.Mutex
	want []probe.Job
	kept []*agentproto.CheckResult
	last map[string]string // the last code of a check, to tell the hub about a change at once
}

// New makes a collector. allow are private networks that may be asked besides those of the machine.
// changed is called when an address begins to answer or stops.
func New(allow []netip.Prefix, changed func(), log *slog.Logger) *Collector {
	c := &Collector{allow: allow, changed: changed, log: log, local: interfaces, news: make(chan struct{}, 1), last: map[string]string{}}
	dialer := net.Dialer{Timeout: dialTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		return c.allowed(ap.Addr())
	}}
	c.runner = &probe.Runner{
		Way:    probe.Way{Dial: dialer.DialContext, Allow: c.allowed, Blocked: func(err error) bool { return errors.Is(err, errForbidden) }},
		AtOnce: atOnce, Done: c.done,
	}
	return c
}

func interfaces() (out []netip.Prefix) {
	list, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range list {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, netip.PrefixFrom(p.Addr().Unmap(), p.Bits()))
		}
	}
	return out
}

// allowed lets the checks go to the machine, to its networks, to the internet, and where the owner of
// the machine has allowed. Other private networks may belong to somebody else: a check tells whether
// a port is open. The metadata of clouds is closed always.
func (c *Collector) allowed(a netip.Addr) error {
	a = a.Unmap()
	if (safenet.Net{AllowLoopback: true}).Check(a) != nil {
		return errForbidden
	}
	in := func(list []netip.Prefix) bool {
		return slices.ContainsFunc(list, func(p netip.Prefix) bool { return p.Contains(a) })
	}
	if a.IsLoopback() || !private(a) || in(c.allow) || in(c.local()) {
		return nil
	}
	return errForbidden
}

// shared is for networks of providers and for VPN like Tailscale.
var shared = netip.MustParsePrefix("100.64.0.0/10")

func private(a netip.Addr) bool { return a.IsPrivate() || shared.Contains(a) }

// Apply takes the whole list of checks from the hub.
func (c *Collector) Apply(list []*agentproto.CheckTarget) {
	if len(list) > maxChecks {
		c.log.Warn("the hub wants too many addresses to be checked, the rest is left out", "checks", len(list), "limit", maxChecks)
		list = list[:maxChecks]
	}
	want := make([]probe.Job, 0, len(list))
	for _, t := range list {
		j := probe.Job{
			ID: t.GetId(), Version: int64(t.GetVersion()), Every: min(max(time.Duration(t.GetIntervalS())*time.Second, minInterval), maxInterval), //nolint:gosec // it goes back as it is
			Check: probe.Check{Kind: t.GetKind(), Target: t.GetTarget(), Options: probe.Options{
				TimeoutS: int64(t.GetTimeoutS()), Method: t.GetMethod(), Status: t.GetStatus(), Text: t.GetText(), NoText: t.GetNoText(), Insecure: t.GetInsecure(),
				TLS: t.GetTls(), Record: t.GetRecord(), Expect: t.GetExpect(), Server: t.GetServer(),
			}},
		}
		if bad := j.Clean(); bad != "" {
			c.log.Warn("a check of the hub is not clear, update the agent", "field", bad)
			continue
		}
		want = append(want, j)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.Equal(c.want, want) {
		return
	}
	c.want = want
	for key := range c.last {
		if !slices.ContainsFunc(want, func(j probe.Job) bool { return keyOf(j) == key }) {
			delete(c.last, key)
		}
	}
	select {
	case c.news <- struct{}{}:
	default:
	}
}

func keyOf(j probe.Job) string { return fmt.Sprintf("%s/%d", j.ID, j.Version) }

// Run makes checks until ctx is done.
func (c *Collector) Run(ctx context.Context) error {
	defer c.runner.Wait()
	for {
		c.mu.Lock()
		want := c.want
		c.mu.Unlock()
		c.runner.Set(ctx, want)
		select {
		case <-ctx.Done():
			return nil
		case <-c.news:
		}
	}
}

func us(d time.Duration) uint64 { return uint64(max(0, d.Microseconds())) }

func (c *Collector) done(_ context.Context, j probe.Job, r probe.Result) {
	one := &agentproto.CheckResult{
		Id: j.ID, Version: uint64(j.Version), AtMs: r.At.UnixMilli(), TookUs: us(r.Took), Code: r.Code, Detail: r.Detail, Status: uint32(r.Status), //nolint:gosec // they are small
		DnsUs: us(r.Phases.DNS), ConnectUs: us(r.Phases.Connect), TlsUs: us(r.Phases.TLS), WaitUs: us(r.Phases.Wait), ReadUs: us(r.Phases.Read),
	}
	if !r.CertTo.IsZero() {
		one.CertFromMs, one.CertToMs = r.CertFrom.UnixMilli(), r.CertTo.UnixMilli()
	}
	c.mu.Lock()
	if c.kept = append(c.kept, one); len(c.kept) > maxKept {
		c.kept = slices.Delete(c.kept, 0, len(c.kept)-maxKept)
	}
	old, known := c.last[keyOf(j)]
	c.last[keyOf(j)] = r.Code
	c.mu.Unlock()
	if !known || old != r.Code {
		c.changed()
	}
}

// Report returns the results that the hub does not have yet.
func (c *Collector) Report() []*agentproto.CheckResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.kept)
}

// Delivered forgets the results that the hub has taken.
func (c *Collector) Delivered(list []*agentproto.CheckResult) {
	if len(list) == 0 {
		return
	}
	last := list[len(list)-1]
	c.mu.Lock()
	defer c.mu.Unlock()
	// Some of them may have been dropped meanwhile, the rest is in the same order.
	if i := slices.Index(c.kept, last); i >= 0 {
		c.kept = slices.Delete(c.kept, 0, i+1)
	}
}
