package localnet

import (
	"net"
	"testing"
)

func TestIsHostAddress(t *testing.T) {
	for address, want := range map[string]bool{
		"10.0.0.1": true, "172.16.0.1": true, "192.168.137.1": true,
		"100.64.0.0": true, "100.100.1.2": true, "100.127.255.255": true,
		"100.63.255.255": false, "100.128.0.0": false, "8.8.8.8": false,
		"127.0.0.1": false, "169.254.1.2": false, "0.0.0.0": false,
		"::1": false, "fd7a:115c:a1e0::1": false, "": false,
	} {
		if got := IsHostAddress(net.ParseIP(address)); got != want {
			t.Errorf("IsHostAddress(%q) = %v, want %v", address, got, want)
		}
	}
}
