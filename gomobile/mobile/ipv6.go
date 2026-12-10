package mobile

import (
	"net"
	"time"
)

// refreshIPv6 probes IPv6 connectivity and caches the result. Concurrent
// callers (Start warm-up + bridge GetIPv6Available) share one in-flight
// probe instead of racing duplicates.
func (a *App) refreshIPv6() bool {
	a.mu.Lock()
	if a.ipv6Probing {
		a.mu.Unlock()
		return a.ipv6Available
	}
	a.ipv6Probing = true
	a.mu.Unlock()

	available := probeIPv6()
	a.mu.Lock()
	a.ipv6Available = available
	a.ipv6CheckedAt = time.Now()
	a.ipv6Probing = false
	a.mu.Unlock()
	a.dispatchLog("[ipv6] egress available: " + boolText(available))
	a.pushState()
	return available
}

// probeIPv6 reports whether any up interface carries a usable IPv6 address
// beyond link-local/loopback — the same capability check as the desktop app.
// The previous dial-based probe targeted foreign endpoints that are
// unreachable from many networks (e.g. mainland China), reporting false
// negatives on devices that do have IPv6 (#229). ULA addresses count:
// NAT66/NAT64 deployments provide connectivity through them.
func probeIPv6() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP
			if ip.To4() == nil && !ip.IsLinkLocalUnicast() && !ip.IsLoopback() && !ip.IsUnspecified() {
				return true
			}
		}
	}
	return false
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
