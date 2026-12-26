package probes

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func collector(t *testing.T, allow ...netip.Prefix) (c *Collector, changes chan struct{}) {
	changes = make(chan struct{}, 100)
	c = New(allow, func() { changes <- struct{}{} }, slog.New(slog.DiscardHandler))
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = c.Run(ctx) }()
	t.Cleanup(func() { stop(); <-done })
	return c, changes
}

func wait(t *testing.T, ch chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing has changed")
	}
}

func TestResults(t *testing.T) {
	c, changes := collector(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	one := &agentproto.CheckTarget{Id: "a", Version: 3, Kind: "tcp", Target: ln.Addr().String(), IntervalS: 30}
	c.Apply([]*agentproto.CheckTarget{one, {Id: "new", Version: 1, Kind: "carrier-pigeon", Target: "x"}})
	wait(t, changes)
	list := c.Report()
	require.Len(t, list, 1)
	require.Equal(t, []any{"a", uint64(3), ""}, []any{list[0].GetId(), list[0].GetVersion(), list[0].GetCode()})
	require.Positive(t, list[0].GetTookUs())
	require.InDelta(t, time.Now().UnixMilli(), list[0].GetAtMs(), 10_000)

	// The same list changes nothing, another version is asked at once.
	c.Apply([]*agentproto.CheckTarget{one})
	_ = ln.Close()
	c.Apply([]*agentproto.CheckTarget{{Id: "a", Version: 4, Kind: "tcp", Target: ln.Addr().String(), IntervalS: 30}})
	wait(t, changes)
	require.Len(t, c.Report(), 2, "the hub has not confirmed the first one")
	c.Delivered(list)
	list = c.Report()
	require.Len(t, list, 1)
	require.Equal(t, agentproto.ScrapeRefused, list[0].GetCode())
	c.Delivered(list)
	require.Empty(t, c.Report())
	c.Delivered(list)
}

func TestAllowed(t *testing.T) {
	c, _ := collector(t, netip.MustParsePrefix("10.9.0.0/16"))
	c.local = func() []netip.Prefix {
		return []netip.Prefix{netip.MustParsePrefix("127.0.0.1/8"), netip.MustParsePrefix("192.168.1.7/24"), netip.MustParsePrefix("169.254.0.5/16")}
	}
	for text, ok := range map[string]bool{
		"127.0.0.1": true, "192.168.1.7": true, "192.168.1.200": true, "10.9.1.1": true, "1.1.1.1": true, "2606:4700::1111": true,
		"192.168.2.1": false, "10.8.0.1": false, "100.64.0.9": false, "fd12::1": false, "169.254.169.254": false, "fd00:ec2::254": false, "100.100.100.200": false, "0.0.0.0": false, "224.0.0.1": false,
	} {
		require.Equal(t, ok, c.allowed(netip.MustParseAddr(text)) == nil, text)
	}
}
