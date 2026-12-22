package safenet

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCheck(t *testing.T) {
	strict, local := Net{}, Net{AllowLoopback: true}
	for _, a := range []string{"127.0.0.1", "127.9.9.9", "::1", "::ffff:127.0.0.1"} {
		require.ErrorIs(t, strict.check(netip.MustParseAddr(a)), ErrBlocked, a)
		require.NoError(t, local.check(netip.MustParseAddr(a)), a)
	}
	for _, a := range []string{"169.254.169.254", "::ffff:169.254.169.254", "fe80::1", "fd00:ec2::254", "100.100.100.200", "0.0.0.0", "::", "224.0.0.1"} {
		require.ErrorIs(t, strict.check(netip.MustParseAddr(a)), ErrBlocked, a)
		require.ErrorIs(t, local.check(netip.MustParseAddr(a)), ErrBlocked, a)
	}
	require.ErrorIs(t, strict.check(netip.MustParseAddr("64:ff9b::a9fe:a9fe")), ErrBlocked, "the same address behind NAT64")
	require.NoError(t, strict.check(netip.MustParseAddr("64:ff9b::101:101")))
	deny := Net{AllowLoopback: true, Deny: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.1/32")}}
	for _, a := range []string{"10.0.0.5", "::ffff:10.0.0.5", "64:ff9b::a00:5", "127.0.0.1"} {
		require.ErrorIs(t, deny.check(netip.MustParseAddr(a)), ErrBlocked, a)
	}
	for _, a := range []string{"10.0.0.5", "192.168.1.10", "172.17.0.1", "fd12::1", "1.1.1.1", "2606:4700::1111"} {
		require.NoError(t, strict.check(netip.MustParseAddr(a)), a)
	}
}

func TestClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metadata" {
			http.Redirect(w, r, "http://169.254.169.254/latest", http.StatusFound)
		}
	}))
	defer srv.Close()

	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	// A name is resolved first, then checked.
	_, err = Net{Timeout: 2 * time.Second}.Client().Get("http://localhost:" + port)
	require.ErrorIs(t, err, ErrBlocked)

	c := Net{AllowLoopback: true, Timeout: 2 * time.Second}.Client()
	resp, err := c.Get(srv.URL)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	_, err = c.Get(srv.URL + "/metadata")
	require.ErrorIs(t, err, ErrBlocked, "a redirect must be checked too")
}
