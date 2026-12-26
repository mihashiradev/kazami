package probe

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"os"
	"slices"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	// Three packets are enough for a bad connection, the second try sends three more.
	pings     = 3
	pingEvery = time.Second
)

// ping sends packets until the first answer.
func (w Way) ping(ctx context.Context, c Check, r *Result) error {
	list, err := net.DefaultResolver.LookupNetIP(ctx, "ip", c.Target)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return &Failure{Code: agentproto.ScrapeDNS}
	}
	for i := range list {
		list[i] = list[i].Unmap()
	}
	// Few machines have IPv6 everywhere.
	at := list[max(0, slices.IndexFunc(list, netip.Addr.Is4))]
	if err := w.Allow(at); err != nil {
		return err
	}
	conn, to, err := pinger(at)
	if err != nil {
		return &Failure{Code: agentproto.ProbeNoPing}
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	key := make([]byte, 16) // answers to others come here too
	_, _ = rand.Read(key)   // it never fails
	var kind icmp.Type = ipv4.ICMPTypeEcho
	proto := 1
	if at.Is6() {
		kind, proto = ipv6.ICMPTypeEchoRequest, 58
	}
	buf := make([]byte, 1500)
	var sent [pings]time.Time
	for i := range pings {
		raw, err := (&icmp.Message{Type: kind, Body: &icmp.Echo{ID: os.Getpid() & 0xffff, Seq: i + 1, Data: key}}).Marshal(nil)
		if err != nil {
			return err
		}
		sent[i] = time.Now()
		if _, err := conn.WriteTo(raw, to); err != nil {
			return err // there is no way to the network
		}
		until := sent[i].Add(pingEvery)
		if end, ok := ctx.Deadline(); ok && (i == pings-1 || end.Before(until)) {
			until = end
		}
		for {
			_ = conn.SetReadDeadline(until)
			if ctx.Err() != nil {
				return context.DeadlineExceeded
			}
			n, _, err := conn.ReadFrom(buf)
			if errors.Is(err, os.ErrDeadlineExceeded) {
				break
			}
			if err != nil {
				return err
			}
			m, err := icmp.ParseMessage(proto, buf[:n])
			if err != nil {
				continue
			}
			echo, ok := m.Body.(*icmp.Echo)
			reply := m.Type == ipv4.ICMPTypeEchoReply || m.Type == ipv6.ICMPTypeEchoReply
			if ok && reply && slices.Equal(echo.Data, key) && echo.Seq >= 1 && echo.Seq <= i+1 {
				r.Took = max(time.Since(sent[echo.Seq-1]), time.Microsecond)
				return nil
			}
		}
	}
	return context.DeadlineExceeded
}

// pinger opens a socket for ICMP: the one that needs no rights if the system has it, or a raw one.
func pinger(at netip.Addr) (*icmp.PacketConn, net.Addr, error) {
	easy, raw, all := "udp4", "ip4:icmp", "0.0.0.0"
	if at.Is6() {
		easy, raw, all = "udp6", "ip6:ipv6-icmp", "::"
	}
	if c, err := icmp.ListenPacket(easy, all); err == nil {
		return c, &net.UDPAddr{IP: at.AsSlice()}, nil
	}
	c, err := icmp.ListenPacket(raw, all)
	return c, &net.IPAddr{IP: at.AsSlice()}, err
}
