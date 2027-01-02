package app

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// checkIPv6Available reports whether any up interface carries a real global
// unicast IPv6 address suitable for outbound IPv6 connectivity. Link-local,
// loopback, multicast, ULA (fc00::/7), Teredo (2001:0000::/32) and 6to4
// (2002::/16) are ignored, and common virtual tunnel adapters are skipped:
// Windows commonly keeps a Teredo pseudo-interface address even when the
// machine has no working native IPv6.
func (a *App) checkIPv6Available() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		if isVirtualTunnelInterface(iface) {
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
			if isUsableGlobalIPv6(ipnet.IP) {
				return true
			}
		}
	}
	return false
}

// GetIPv6Available returns whether the current network has usable IPv6.
func (a *App) GetIPv6Available() bool {
	return a.checkIPv6Available()
}

// RefreshIPv6Check re-checks IPv6 availability, notifies the frontend and
// returns the current result.
func (a *App) RefreshIPv6Check() bool {
	available := a.checkIPv6Available()
	a.appendLog(fmt.Sprintf("[network] IPv6 availability check: %v", available))
	a.emitFrontendState()
	return available
}

// startIPv6Monitor re-checks IPv6 availability every 10 minutes while the
// app runs. Runs until shutdown; use RefreshIPv6Check from Settings for an
// immediate re-check.
func (a *App) startIPv6Monitor() {
	a.runSafeAsync("ipv6 monitor", func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.RefreshIPv6Check()
			case <-a.ctx.Done():
				return
			}
		}
	})
}

// isUsableGlobalIPv6 reports whether ip is a real global unicast IPv6 address
// suitable for outbound IPv6 connectivity. Link-local, loopback, multicast,
// ULA (fc00::/7), Teredo (2001:0000::/32) and 6to4 (2002::/16) are excluded:
// Windows commonly keeps a Teredo pseudo-interface address even without
// working native IPv6, which must not be treated as IPv6 availability.
func isUsableGlobalIPv6(ip net.IP) bool {
	if ip == nil || ip.To4() != nil {
		return false
	}
	if ip.IsLinkLocalUnicast() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	// ULA is a real IPv6 network too; accept it alongside global unicast.
	isULA := len(ip.To16()) == 16 && ip.To16()[0]&0xfe == 0xfc
	if !ip.IsGlobalUnicast() && !isULA {
		return false
	}
	v6 := ip.To16()
	if len(v6) != 16 {
		return false
	}
	// Teredo 2001:0000::/32
	if v6[0] == 0x20 && v6[1] == 0x01 && v6[2] == 0x00 && v6[3] == 0x00 {
		return false
	}
	// 6to4 2002::/16
	if v6[0] == 0x20 && v6[1] == 0x02 {
		return false
	}
	return true
}

// isVirtualTunnelInterface filters common Windows/virtual tunnel adapters
// that may carry a synthetic IPv6 address without usable IPv6 egress.
func isVirtualTunnelInterface(iface net.Interface) bool {
	name := strings.ToLower(iface.Name)
	for _, key := range []string{"teredo", "isatap", "6to4", "pseudo-interface", "loopback"} {
		if strings.Contains(name, key) {
			return true
		}
	}
	return false
}
