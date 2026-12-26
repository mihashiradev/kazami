// Package probe asks sites and other addresses whether they answer. The hub and the agents do it in
// the same way.
package probe

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/valid"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Kinds of checks.
const (
	HTTP = "http"
	TCP  = "tcp"
	Ping = "ping"
	DNS  = "dns"
)

// Kinds lists them all.
var Kinds = []string{HTTP, TCP, Ping, DNS}

// Records are the types of DNS records that can be asked for.
var Records = []string{"A", "AAAA", "CNAME", "MX", "NS", "TXT"}

// Options are the details of a check. Every kind has its own.
type Options struct {
	TimeoutS int64 `json:"timeoutS,omitempty" minimum:"1" maximum:"10" description:"10 seconds by default"`

	Method   string `json:"method,omitempty" enum:",GET,HEAD" description:"HTTP: GET by default"`
	Status   string `json:"status,omitempty" description:"HTTP: good answers, like 200,300-399; 200-399 by default"`
	Text     string `json:"text,omitempty" maxLength:"200" description:"HTTP: a text that the page must have"`
	NoText   bool   `json:"noText,omitempty" description:"HTTP: the page must not have the text"`
	Insecure bool   `json:"insecure,omitempty" description:"HTTP and TCP with TLS: do not check who has signed the certificate. Its term is still watched"`

	TLS bool `json:"tls,omitempty" description:"TCP: begin encryption and watch the certificate"`

	Record string `json:"record,omitempty" enum:",A,AAAA,CNAME,MX,NS,TXT" description:"DNS: A by default"`
	Expect string `json:"expect,omitempty" maxLength:"200" description:"DNS: a value that has to be in the answer"`
	Server string `json:"server,omitempty" description:"DNS: address of a server; the one of the machine by default"`
}

// Check is what to ask.
type Check struct {
	Kind, Target string
	Options
}

// Phases are the parts of an HTTP request.
type Phases struct {
	DNS, Connect, TLS, Wait, Read time.Duration
}

// Result is an answer.
type Result struct {
	At   time.Time
	Took time.Duration
	// Code is one of the codes Probe… or Scrape… of agentproto, empty if all is well.
	Code, Detail string
	Status       int // of HTTP
	Phases       Phases
	// CertFrom and CertTo are the term of the certificate that ends first, zero if there is none.
	CertFrom, CertTo time.Time
}

// OK reports whether the address answers as it should.
func (r Result) OK() bool { return r.Code == "" }

// Way is how to get to addresses.
type Way struct {
	// Dial connects to an address and refuses the forbidden ones.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
	// Allow refuses addresses for a ping.
	Allow func(netip.Addr) error
	// Blocked tells whether an error means a refusal of one of the two.
	Blocked func(error) bool
	// Pause is before the second try, 2 seconds by default.
	Pause time.Duration
}

const (
	defaultTimeout = 10 * time.Second
	secondTry      = 2 * time.Second
	maxText        = 200
	maxTarget      = 2000
)

// Failure is why a check did not pass.
type Failure struct{ Code, Detail string }

func (f *Failure) Error() string { return strings.TrimSpace(f.Code + " " + f.Detail) }

// final are the codes that a second try cannot change.
var final = []string{agentproto.ScrapeForbidden, agentproto.ProbeNoPing}

// Run makes a check. One lost packet is not a trouble yet, so a failure counts only after the second
// one in a row.
func (w Way) Run(ctx context.Context, c Check) Result {
	started := time.Now()
	r := w.Once(ctx, c)
	if !r.OK() && ctx.Err() == nil && !slices.Contains(final, r.Code) {
		pause := w.Pause
		if pause == 0 {
			pause = secondTry
		}
		t := time.NewTimer(pause)
		defer t.Stop()
		select {
		case <-ctx.Done():
		case <-t.C:
			r = w.Once(ctx, c)
		}
	}
	r.At = started
	return r
}

// Once makes a check without the second try, for a person who waits for the answer.
func (w Way) Once(ctx context.Context, c Check) (r Result) {
	limit := time.Duration(c.TimeoutS) * time.Second
	if limit <= 0 || limit > defaultTimeout {
		limit = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	started := time.Now()
	r.At = started
	var err error
	switch c.Kind {
	case HTTP:
		err = w.http(ctx, c, &r)
	case TCP:
		err = w.tcp(ctx, c, &r)
	case Ping:
		err = w.ping(ctx, c, &r)
	case DNS:
		err = w.dns(ctx, c)
	default:
		err = &Failure{Code: agentproto.ScrapeFailed}
	}
	if r.Took == 0 {
		r.Took = max(time.Since(started), time.Microsecond) // the clock of Windows is coarse
	}
	if err != nil {
		f := w.explain(err)
		r.Code, r.Detail = f.Code, f.Detail
	}
	return r
}

var (
	hostName = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_.-]{0,251}[A-Za-z0-9_])?\.?$`)
	ranges   = regexp.MustCompile(`^\d{3}(-\d{3})?(,\d{3}(-\d{3})?){0,9}$`)
)

func isHost(s string) bool {
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Zone() == ""
	}
	return hostName.MatchString(s) && !strings.Contains(s, "..")
}

// splitPort reads host:port.
func splitPort(s string) (host, port string, ok bool) {
	host, port, err := net.SplitHostPort(s)
	n, bad := strconv.ParseUint(port, 10, 16)
	return host, port, err == nil && bad == nil && n > 0 && isHost(host)
}

// Clean checks what a person has typed and brings it to one form. What does not belong to the kind is
// left out. bad names the wrong field.
func (c *Check) Clean() (bad string) {
	c.Target = strings.TrimSpace(c.Target)
	if c.Target == "" || len(c.Target) > maxTarget {
		return "target"
	}
	in := c.Options
	c.Options = Options{TimeoutS: in.TimeoutS}
	if in.TimeoutS < 0 || in.TimeoutS > int64(defaultTimeout/time.Second) {
		return "timeoutS"
	}
	switch c.Kind {
	case HTTP:
		if !strings.Contains(c.Target, "://") {
			c.Target = "https://" + c.Target
		}
		u, err := url.Parse(c.Target)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || !isHost(u.Hostname()) || u.User != nil {
			return "target"
		}
		u.Fragment = ""
		c.Target = u.String()
		c.Status = strings.ReplaceAll(in.Status, " ", "")
		if c.Status != "" && !ranges.MatchString(c.Status) {
			return "status"
		}
		if c.Method = in.Method; !slices.Contains([]string{"", "GET", "HEAD"}, c.Method) {
			return "method"
		}
		if c.Text = strings.TrimSpace(in.Text); !valid.Text(c.Text, 0, maxText) || c.Text != "" && c.Method == "HEAD" {
			return "text"
		}
		c.NoText, c.Insecure = in.NoText && c.Text != "", in.Insecure && u.Scheme == "https"
	case TCP:
		if _, _, ok := splitPort(c.Target); !ok {
			return "target"
		}
		c.TLS, c.Insecure = in.TLS, in.TLS && in.Insecure
	case Ping:
		if !isHost(c.Target) {
			return "target"
		}
	case DNS:
		if _, err := netip.ParseAddr(c.Target); err == nil || !isHost(c.Target) {
			return "target"
		}
		c.Target = strings.TrimSuffix(c.Target, ".")
		if c.Record = in.Record; c.Record != "" && !slices.Contains(Records, c.Record) {
			return "record"
		}
		if c.Expect = strings.TrimSpace(in.Expect); !valid.Text(c.Expect, 0, maxText) {
			return "expect"
		}
		if c.Server = strings.TrimSpace(in.Server); c.Server != "" && !isHost(c.Server) {
			if _, _, ok := splitPort(c.Server); !ok {
				return "server"
			}
		}
	default:
		return "kind"
	}
	return ""
}

// good reports whether a status of HTTP is one of the good ones.
func good(status int, list string) bool {
	if list == "" {
		return status >= 200 && status < 400
	}
	for one := range strings.SplitSeq(list, ",") {
		from, to, more := strings.Cut(one, "-")
		a, _ := strconv.Atoi(from) // Clean has checked them
		b := a
		if more {
			b, _ = strconv.Atoi(to)
		}
		if status >= a && status <= b {
			return true
		}
	}
	return false
}

func (w Way) explain(err error) *Failure {
	var known *Failure
	switch {
	case errors.As(err, &known):
		return known
	case w.Blocked != nil && w.Blocked(err):
		return &Failure{Code: agentproto.ScrapeForbidden}
	}
	return network(err)
}
