package scrape

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/exporter"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/promtext"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	hostNetwork     = "host"
	containerPrefix = "container:"
	dialTimeout     = 5 * time.Second
)

// errNotYet means that Docker does not answer. The host itself tells people about that.
var errNotYet = errors.New("containers are not known")

// wsaRefused is ECONNREFUSED of Windows, where only tests run.
const wsaRefused = syscall.Errno(10061)

// errForbidden means that the owner of the machine has not allowed the address.
var errForbidden = errors.New("the address is not allowed")

// place is one address of a target.
type place struct {
	labels []wire.Label
	// dial is where to connect instead of the host of the url, empty if the url tells it.
	dial string
	// mine are addresses of containers of the machine.
	mine []netip.Addr
	// database is what an exporter has to read, or err is why it cannot.
	database exporter.Target
	err      error
}

// interfaces returns the networks that the machine is in.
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

// near reports whether an address is in a network of the machine. An address of another network,
// such as an overlay of Swarm, could lead to a stranger outside.
func near(nets []netip.Prefix, a netip.Addr) bool {
	return slices.ContainsFunc(nets, func(p netip.Prefix) bool { return p.Contains(a) })
}

// addresses returns the addresses of a container in its networks.
func addresses(c *containers.Container) (out []netip.Addr) {
	for _, n := range c.NetworkSettings.Networks {
		for _, text := range []string{n.IPAddress, n.GlobalIPv6Address} {
			if a, err := netip.ParseAddr(text); err == nil {
				out = append(out, a.Unmap())
			}
		}
	}
	slices.SortFunc(out, func(a, b netip.Addr) int { return a.Compare(b) }) // IPv4 goes first
	return out
}

// places finds where a target is now.
func (c *Collector) places(ctx context.Context, t *agentproto.ScrapeTarget) ([]place, error) {
	u, err := url.Parse(t.GetUrl())
	if err != nil {
		return nil, &failure{code: agentproto.ScrapeFailed}
	}
	list, _, dockerErr := c.Containers.Current()
	if t.GetContainer() == "" {
		one := place{labels: wire.Labels("job", t.GetName(), "instance", promtext.Instance(t.GetUrl()))}
		for i := range list {
			one.mine = append(one.mine, addresses(&list[i])...)
		}
		return []place{one}, nil
	}
	if dockerErr != nil {
		return nil, errNotYet
	}
	all := slices.DeleteFunc(slices.Clone(list), func(b containers.Container) bool {
		return b.Name() != t.GetContainer() && b.Group() != t.GetContainer()
	})
	if len(all) == 0 {
		return nil, &failure{code: agentproto.ScrapeGone}
	}
	all = slices.DeleteFunc(all, func(b containers.Container) bool { return !b.Running() })
	if len(all) == 0 {
		return nil, &failure{code: agentproto.ScrapeStopped}
	}
	port, nets := portOf(u), c.local()
	var gateways map[string]string
	var out []place
	for _, box := range all[:min(len(all), maxContainers)] {
		dial := where(&box, list, port, nets)
		if dial == "" && box.Swarm() {
			if gateways == nil {
				if gateways, err = c.Gateways(ctx); err != nil {
					gateways = map[string]string{}
				}
			}
			if a, err := netip.ParseAddr(gateways[box.ID]); err == nil && near(nets, a) {
				dial = net.JoinHostPort(a.String(), port)
			}
		}
		if dial == "" {
			dial = published(&box, port)
		}
		if dial == "" {
			return nil, &failure{agentproto.ScrapeNoWay, box.Name()}
		}
		out = append(out, place{dial: dial, labels: wire.Labels("job", t.GetName(), "instance", box.Name()+":"+port, "container", box.Name(), "service", box.Program(), "compose", box.Compose())})
	}
	return out, nil
}

// where finds the address of a container inside of the machine, empty if there is none.
func where(box *containers.Container, list []containers.Container, port string, nets []netip.Prefix) string {
	mode := box.HostConfig.NetworkMode
	if id, ok := strings.CutPrefix(mode, containerPrefix); ok {
		i := slices.IndexFunc(list, func(b containers.Container) bool { return b.ID == id })
		if i < 0 {
			return ""
		}
		box, mode = &list[i], list[i].HostConfig.NetworkMode
	}
	if mode == hostNetwork {
		return net.JoinHostPort("127.0.0.1", port)
	}
	for _, a := range addresses(box) {
		if near(nets, a) || box.Pod != nil { // the cluster itself has told that this pod is here
			return net.JoinHostPort(a.String(), port)
		}
	}
	return ""
}

// published finds the port of the machine that leads to a port of a container.
func published(box *containers.Container, port string) string {
	for _, p := range box.Ports {
		if p.Type != "tcp" || p.PublicPort == 0 || strconv.Itoa(int(p.PrivatePort)) != port {
			continue
		}
		at := "127.0.0.1"
		if a, err := netip.ParseAddr(p.IP); err == nil && !a.IsUnspecified() {
			at = a.String()
		}
		return net.JoinHostPort(at, strconv.Itoa(int(p.PublicPort)))
	}
	return ""
}

// client makes a client for one request. The address is checked after its name has been resolved,
// right before the connection, so a name cannot lead around the check.
func (c *Collector) client(p place) *http.Client {
	nets := c.local()
	dialer := net.Dialer{Timeout: dialTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		return c.allowed(ap.Addr().Unmap(), p, nets)
	}}
	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				if p.dial != "" {
					address = p.dial
				}
				return dialer.DialContext(ctx, network, address)
			},
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10,
		},
		// A redirect could lead anywhere, and take the password with it.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// allowed decides whether an address may be read: the machine itself, its containers, and what its
// owner has allowed. The metadata of clouds is closed always.
func (c *Collector) allowed(a netip.Addr, p place, nets []netip.Prefix) error {
	if (safenet.Net{AllowLoopback: true}).Check(a) != nil {
		return errForbidden
	}
	switch {
	case p.dial != "": // Docker has told the address
	case a.IsLoopback(), slices.Contains(p.mine, a), near(c.Allow, a):
	case slices.ContainsFunc(nets, func(n netip.Prefix) bool { return n.Addr() == a }): // the machine itself
	default:
		return errForbidden
	}
	return nil
}

// explain turns an error into a code. The text of the error stays here.
func explain(err error) error {
	var (
		dns    *net.DNSError
		record tls.RecordHeaderError
		cert   *tls.CertificateVerificationError
		ca     x509.UnknownAuthorityError
		name   x509.HostnameError
		alert  tls.AlertError
		slow   net.Error
	)
	code := agentproto.ScrapeFailed
	switch {
	case errors.Is(err, errForbidden):
		code = agentproto.ScrapeForbidden
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &slow) && slow.Timeout():
		code = agentproto.ScrapeTimeout
	case errors.As(err, &dns):
		code = agentproto.ScrapeDNS
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, wsaRefused):
		code = agentproto.ScrapeRefused
	case errors.Is(err, http.ErrSchemeMismatch), errors.As(err, &record), errors.As(err, &alert), errors.As(err, &cert), errors.As(err, &ca), errors.As(err, &name):
		code = agentproto.ScrapeTLS
	}
	return &failure{code: code}
}
