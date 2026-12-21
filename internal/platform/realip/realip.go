// Package realip finds the address of a client behind reverse proxies.
package realip

import (
	"net/http"
	"net/netip"
	"strings"
)

// Of returns the address of the client of an HTTP request.
func Of(r *http.Request, trusted []netip.Prefix) netip.Addr {
	return Find(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), trusted)
}

// Find takes the address of the connection and the X-Forwarded-For headers. The header is a list
// where every proxy adds the address it saw to the end, so it is read from the end while the
// proxies are ours.
func Find(remote string, forwarded []string, trusted []netip.Prefix) netip.Addr {
	ap, err := netip.ParseAddrPort(remote)
	if err != nil {
		return netip.IPv4Unspecified()
	}
	ip := ap.Addr().Unmap().WithZone("")
	isProxy := func(ip netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(ip) {
				return true
			}
		}
		return false
	}
	hops := strings.Split(strings.Join(forwarded, ","), ",")
	for i := len(hops) - 1; i >= 0 && isProxy(ip); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		ip = next.Unmap().WithZone("")
	}
	return ip
}
