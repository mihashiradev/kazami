package realip

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWho(t *testing.T) {
	for from, want := range map[string]string{
		"203.0.113.9": "203.0.113.9", "2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64", "2001:db8:1:2::1": "2001:db8:1:2::/64", "::ffff:203.0.113.9": "::ffff:203.0.113.9",
	} {
		require.Equal(t, want, Who(netip.MustParseAddr(from)), from)
	}
}

func TestFindBelievesOnlyTrustedProxies(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	require.Equal(t, "198.51.100.7", Find("10.0.0.2:1", []string{"6.6.6.6, 198.51.100.7, 10.0.0.3"}, trusted).String())
	require.Equal(t, "203.0.113.9", Find("203.0.113.9:1", []string{"6.6.6.6"}, trusted).String())
	require.Equal(t, "10.0.0.2", Find("10.0.0.2:1", []string{"6.6.6.6"}, nil).String())
}
