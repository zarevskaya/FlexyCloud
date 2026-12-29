package config

import (
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{"PORT", "DATA_DIR", "DOMAIN", "TRUST_PROXY", "MAX_UPLOAD_MB", "SESSION_HOURS", "SESSION_IDLE_MINUTES", "LOG_LEVEL"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.Port != 8080 || cfg.DataDir != "/data" || cfg.MaxUploadBytes != 512*1024*1024 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadValidation(t *testing.T) {
	t.Setenv("PORT", "99999")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for out-of-range PORT")
	}

	t.Setenv("PORT", "8080")
	t.Setenv("DOMAIN", "https://cloud.example.com/")
	t.Setenv("TRUST_PROXY", "127.0.0.1, 192.168.1.0/24")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Domain != "cloud.example.com" {
		t.Fatalf("expected normalized domain, got %q", cfg.Domain)
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Fatalf("expected 2 trusted proxies, got %d", len(cfg.TrustedProxies))
	}

	t.Setenv("TRUST_PROXY", "not-an-ip")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid TRUST_PROXY")
	}
}
