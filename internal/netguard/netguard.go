package netguard

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

var (
	// ErrBlockedAddress est retournée lorsqu'une adresse résolue appartient à une plage réservée (IMDS, link-local, multicast, unspecified).
	ErrBlockedAddress = errors.New("adresse réseau réservée bloquée (protection anti-SSRF)")

	blockedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("169.254.0.0/16"),   // Link-local IPv4 / Cloud IMDS (AWS, GCP, Azure, OpenStack)
		netip.MustParsePrefix("fe80::/10"),        // Link-local IPv6
		netip.MustParsePrefix("fd00:ec2::254/128"), // AWS IPv6 IMDS
	}

	transportOnce     sync.Once
	sharedSafeTr      *http.Transport
	sharedInsecureTr  *http.Transport
	defaultDialer     = &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
)

// IsBlockedIP indique si une adresse IP doit être refusée par la protection anti-SSRF.
// Les réseaux privés LAN/Docker (RFC 1918) restent autorisés pour l'auto-hébergement (NAS, MinIO, ClamAV, etc.),
// tandis que les plages link-local, métadonnées cloud (IMDS), unspecified et multicast sont bloquées.
func IsBlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return true
	}
	ip = ip.Unmap()
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// DialContext résout le nom d'hôte, valide TOUTES les adresses IP retournées via IsBlockedIP,
// puis se connecte directement à une IP validée (protection anti DNS-rebinding).
func DialContext(ctx context.Context, d *net.Dialer, network, addr string) (net.Conn, error) {
	if d == nil {
		d = defaultDialer
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("résolution DNS impossible pour %q", host)
	}
	allowed := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		ip = ip.Unmap()
		if IsBlockedIP(ip) {
			return nil, fmt.Errorf("%w (%s)", ErrBlockedAddress, ip.String())
		}
		allowed = append(allowed, ip)
	}
	var lastErr error
	for _, ip := range allowed {
		conn, derr := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	return nil, lastErr
}

// DialTCP établit une connexion TCP protégée contre le SSRF vers host:port avec le timeout indiqué.
func DialTCP(ctx context.Context, host, port string, timeout time.Duration) (net.Conn, error) {
	d := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	return DialContext(ctx, d, "tcp", net.JoinHostPort(host, port))
}

func newTransport(skipTLS bool) *http.Transport {
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return DialContext(ctx, defaultDialer, network, addr)
		},
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: skipTLS, //nolint:gosec // opt-in explicite admin pour LAN auto-signé
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
	}
}

// SharedTransport renvoie un pool http.Transport réutilisable (évite les fuites de connexions/goroutines).
func SharedTransport(skipTLS bool) *http.Transport {
	transportOnce.Do(func() {
		sharedSafeTr = newTransport(false)
		sharedInsecureTr = newTransport(true)
	})
	if skipTLS {
		return sharedInsecureTr
	}
	return sharedSafeTr
}
