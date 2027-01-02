package app

import (
	"net"
	"testing"
)

func TestIsUsableGlobalIPv6(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"2400:3200::1", true},
		{"2606:4700:4700::1111", true},
		{"fd00::1", true},
		{"fc00::1", true},
		{"fe80::1", false},
		{"::1", false},
		{"2001:0:14c9:d502:c34:fa84:49a4:5db6", false},
		{"2002:c000:204::1", false},
		{"192.168.1.1", false},
	}
	for _, c := range cases {
		if got := isUsableGlobalIPv6(net.ParseIP(c.ip)); got != c.want {
			t.Errorf("isUsableGlobalIPv6(%s) = %v, want %v", c.ip, got, c.want)
		}
	}
	if !isVirtualTunnelInterface(net.Interface{Name: "Teredo Tunneling Pseudo-Interface"}) {
		t.Error("Teredo should be treated as virtual tunnel")
	}
	if isVirtualTunnelInterface(net.Interface{Name: "WLAN"}) {
		t.Error("WLAN should not be treated as virtual tunnel")
	}
}
