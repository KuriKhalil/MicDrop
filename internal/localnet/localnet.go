// Package localnet recognizes the addresses the host may listen on.
package localnet

import "net"

var overlay = net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// IsHostAddress reports whether ip is an IPv4 LAN address (RFC 1918) or an
// address of the 100.64.0.0/10 range used by overlay networks like Tailscale.
func IsHostAddress(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && (v4.IsPrivate() || overlay.Contains(v4))
}
