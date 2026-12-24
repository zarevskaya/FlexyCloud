package antivirus

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

const (
	dialTimeout = 5 * time.Second
	scanTimeout = 2 * time.Minute
	chunkSize   = 32 * 1024
)

// Result représente le résultat d'un scan ClamAV.
type Result struct {
	Infected  bool
	Signature string
	Raw       string
}

// Ping vérifie que le démon clamd répond sur addr (ex. "clamav:3310").
func Ping(ctx context.Context, addr string) error {
	resp, err := simpleCmd(ctx, addr, "zPING\x00")
	if err != nil {
		return err
	}
	if resp != "PONG" {
		return fmt.Errorf("réponse clamd inattendue : %q", resp)
	}
	return nil
}

// Version retourne la version du démon clamd et de sa base de signatures.
func Version(ctx context.Context, addr string) (string, error) {
	return simpleCmd(ctx, addr, "zVERSION\x00")
}

var blockedIMDSPrefixes = []netip.Prefix{
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
}

func isBlockedIMDSIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	for _, p := range blockedIMDSPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func safeDialClamAV(ctx context.Context, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("résolution DNS impossible pour %q", host)
	}
	var allowed []netip.Addr
	for _, ip := range ips {
		ip = ip.Unmap()
		if isBlockedIMDSIP(ip) {
			return nil, errors.New("adresse réseau réservée bloquée (protection anti-SSRF)")
		}
		allowed = append(allowed, ip)
	}
	d := net.Dialer{Timeout: dialTimeout}
	var lastErr error
	for _, ip := range allowed {
		conn, derr := d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	return nil, lastErr
}

func simpleCmd(ctx context.Context, addr, cmd string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", errors.New("adresse ClamAV vide")
	}
	conn, err := safeDialClamAV(ctx, addr)
	if err != nil {
		return "", fmt.Errorf("connexion ClamAV (%s) impossible : %w", addr, err)
	}
	defer conn.Close()

	deadline := time.Now().Add(dialTimeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	if _, err := conn.Write([]byte(cmd)); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(conn).ReadString('\x00')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(strings.TrimRight(line, "\x00\r\n")), nil
}

// ScanReader envoie le flux r à clamd via la commande INSTREAM (sans écriture disque).
func ScanReader(ctx context.Context, addr string, r io.Reader) (Result, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return Result{}, errors.New("adresse ClamAV vide")
	}
	conn, err := safeDialClamAV(ctx, addr)
	if err != nil {
		return Result{}, fmt.Errorf("connexion ClamAV (%s) impossible : %w", addr, err)
	}
	defer conn.Close()

	deadline := time.Now().Add(scanTimeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return Result{}, err
	}

	buf := make([]byte, chunkSize)
	var hdr [4]byte
	for {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		n, readErr := r.Read(buf)
		if n > 0 {
			binary.BigEndian.PutUint32(hdr[:], uint32(n))
			if _, err := conn.Write(hdr[:]); err != nil {
				return Result{}, err
			}
			if _, err := conn.Write(buf[:n]); err != nil {
				return Result{}, err
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return Result{}, readErr
		}
	}

	// Fin du flux INSTREAM : 4 octets à zéro
	binary.BigEndian.PutUint32(hdr[:], 0)
	if _, err := conn.Write(hdr[:]); err != nil {
		return Result{}, err
	}

	line, err := bufio.NewReader(conn).ReadString('\x00')
	if err != nil && !errors.Is(err, io.EOF) {
		return Result{}, err
	}
	raw := strings.TrimSpace(strings.TrimRight(line, "\x00\r\n"))

	if strings.HasSuffix(raw, "OK") {
		return Result{Infected: false, Raw: raw}, nil
	}
	if strings.HasSuffix(raw, "FOUND") {
		sig := strings.TrimPrefix(raw, "stream:")
		sig = strings.TrimSpace(strings.TrimSuffix(sig, "FOUND"))
		if sig == "" {
			sig = "Malware détecté"
		}
		return Result{Infected: true, Signature: sig, Raw: raw}, nil
	}
	return Result{Raw: raw}, fmt.Errorf("erreur scan ClamAV : %s", raw)
}
