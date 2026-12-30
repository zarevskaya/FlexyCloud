package netguard

import (
	"net/netip"
	"testing"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"169.254.169.254", // AWS/GCP/Azure IMDS
		"169.254.0.1",     // Link-local IPv4
		"fe80::1",         // Link-local IPv6
		"fd00:ec2::254",   // AWS IPv6 IMDS
		"0.0.0.0",         // Unspecified IPv4
		"::",              // Unspecified IPv6
		"224.0.0.1",       // Multicast IPv4
		"ff02::1",         // Multicast IPv6
		"::ffff:169.254.169.254",
	}
	for _, s := range blocked {
		ip := netip.MustParseAddr(s)
		if !IsBlockedIP(ip) {
			t.Errorf("IsBlockedIP(%s) = false, want true", s)
		}
	}

	allowed := []string{
		"192.168.1.10", // LAN self-hosted
		"10.0.0.5",     // Docker / LAN
		"172.17.0.2",   // Docker bridge
		"127.0.0.1",    // Loopback local
		"1.1.1.1",      // Public IPv4
		"2606:4700::1", // Public IPv6
	}
	for _, s := range allowed {
		ip := netip.MustParseAddr(s)
		if IsBlockedIP(ip) {
			t.Errorf("IsBlockedIP(%s) = true, want false", s)
		}
	}
}
