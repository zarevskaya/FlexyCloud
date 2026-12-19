package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config rassemble les réglages validés au démarrage du serveur.
type Config struct {
	Port               int
	DataDir            string
	StorageDir         string
	DBPath             string
	Domain             string
	TrustProxyAll      bool
	TrustedProxies     []netip.Prefix
	MaxUploadBytes     int64
	SessionHours       int
	SessionIdleMinutes int
	TrashRetentionDays int
	LogLevel           string
}

// Load lit les variables d'environnement et échoue immédiatement en cas d'erreur.
func Load() (Config, error) {
	port, err := envInt("PORT", 8080, 1, 65535)
	if err != nil {
		return Config{}, err
	}
	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = "/data"
	}
	dataDir = filepath.Clean(dataDir)

	domain := strings.ToLower(strings.TrimSpace(os.Getenv("DOMAIN")))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimRight(domain, "/")
	if domain != "" && (strings.ContainsAny(domain, " /\t\r\n") || !strings.Contains(domain, ".")) {
		return Config{}, fmt.Errorf("DOMAIN invalide : %q", domain)
	}

	trustAll, proxies, err := parseTrustProxy(os.Getenv("TRUST_PROXY"))
	if err != nil {
		return Config{}, err
	}

	maxUploadMB, err := envInt("MAX_UPLOAD_MB", 512, 1, 102400)
	if err != nil {
		return Config{}, err
	}
	sessionHours, err := envInt("SESSION_HOURS", 24, 1, 720)
	if err != nil {
		return Config{}, err
	}
	idleMin, err := envInt("SESSION_IDLE_MINUTES", 60, 0, 10080)
	if err != nil {
		return Config{}, err
	}
	trashDays, err := envInt("TRASH_RETENTION_DAYS", 30, 0, 3650)
	if err != nil {
		return Config{}, err
	}

	logLevel := strings.ToLower(strings.TrimSpace(os.Getenv("LOG_LEVEL")))
	if logLevel == "" {
		logLevel = "info"
	}
	switch logLevel {
	case "debug", "info", "warn", "error":
	default:
		return Config{}, fmt.Errorf("LOG_LEVEL invalide : %q (debug, info, warn, error)", logLevel)
	}

	return Config{
		Port:               port,
		DataDir:            dataDir,
		StorageDir:         filepath.Join(dataDir, "storage"),
		DBPath:             filepath.Join(dataDir, "cloud.db"),
		Domain:             domain,
		TrustProxyAll:      trustAll,
		TrustedProxies:     proxies,
		MaxUploadBytes:     int64(maxUploadMB) * 1024 * 1024,
		SessionHours:       sessionHours,
		SessionIdleMinutes: idleMin,
		TrashRetentionDays: trashDays,
		LogLevel:           logLevel,
	}, nil
}

func envInt(name string, def, min, max int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min || v > max {
		return 0, fmt.Errorf("%s invalide : attendu un entier entre %d et %d", name, min, max)
	}
	return v, nil
}

func parseTrustProxy(raw string) (bool, []netip.Prefix, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "0" || s == "false" || s == "no" {
		return false, nil, nil
	}
	if s == "1" || s == "true" || s == "yes" {
		return true, nil, nil
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' })
	var out []netip.Prefix
	for _, p := range parts {
		if strings.Contains(p, "/") {
			pref, err := netip.ParsePrefix(p)
			if err != nil {
				return false, nil, fmt.Errorf("TRUST_PROXY invalide (%q) : %w", p, err)
			}
			out = append(out, pref.Masked())
		} else {
			addr, err := netip.ParseAddr(p)
			if err != nil {
				return false, nil, fmt.Errorf("TRUST_PROXY invalide (%q) : %w", p, err)
			}
			addr = addr.Unmap()
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	if len(out) == 0 {
		return false, nil, errors.New("TRUST_PROXY vide")
	}
	return false, out, nil
}
