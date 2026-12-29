package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfigBackupRestoreOver64KB(t *testing.T) {
	env := newTestEnv(t, 10<<20)
	origin := "http://example.local"

	rec := env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "admin",
		"password": "SuperSecretPass123!",
	}, nil, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()

	// Injecte un réglage volumineux (> 90 Ko incompressible) pour dépasser 64 Ko après chiffrement
	// On utilise une chaîne pseudo-aléatoire déterministe pour éviter que gzip la réduise sous 64 Ko.
	buf := make([]byte, 96*1024)
	state := uint32(0x12345678)
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	for i := range buf {
		state = state*1664525 + 1013904223
		buf[i] = alphabet[(state>>16)%64]
	}
	if err := env.repo.SetAppSetting(context.Background(), "custom_large_blob", string(buf)); err != nil {
		t.Fatalf("SetAppSetting: %v", err)
	}

	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/backup/config", map[string]any{
		"passphrase": "BackupStrongPassword!42",
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("export config backup = %d: %s", rec.Code, rec.Body.String())
	}
	backupRaw := rec.Body.String()
	if len(backupRaw) <= 64*1024 {
		t.Fatalf("expected backup > 64 KiB, got %d bytes", len(backupRaw))
	}

	// 1. Restauration admin d'un .fcbackup > 64 Ko
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/backup/restore", map[string]any{
		"passphrase": "BackupStrongPassword!42",
		"backup":     backupRaw,
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin restore >64KB = %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Restauration depuis l'assistant de première installation (handleSetupRestore) > 64 Ko
	fresh := newTestEnv(t, 10<<20)
	rec = fresh.doJSON(t, http.MethodPost, "/api/v1/auth/setup/restore", map[string]any{
		"code":       fresh.setupCode,
		"passphrase": "BackupStrongPassword!42",
		"backup":     backupRaw,
	}, nil, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup restore >64KB = %d: %s", rec.Code, rec.Body.String())
	}
	settings, err := fresh.repo.GetAppSettings(context.Background())
	if err != nil {
		t.Fatalf("GetAppSettings: %v", err)
	}
	if len(settings["custom_large_blob"]) != len(buf) {
		t.Fatalf("restored setting len = %d, want %d", len(settings["custom_large_blob"]), len(buf))
	}
}

func TestShareMaxDownloadsRangeBypass(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)
	origin := "http://example.local"

	// Upload d'un fichier de 16 octets
	rec := env.uploadFile(t, "secret.txt", []byte("0123456789ABCDEF"), "", aliceCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d: %s", rec.Code, rec.Body.String())
	}
	var uploaded struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &uploaded)

	// Création d'un partage limité à 2 téléchargements
	rec = env.doJSON(t, http.MethodPost, "/api/v1/shares", map[string]any{
		"kind":         "file",
		"id":           uploaded.ID,
		"maxDownloads": 2,
	}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create share = %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	dlWithRange := func(rng string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/shares/"+created.Token+"/download", nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		rr := httptest.NewRecorder()
		env.srv.ServeHTTP(rr, req)
		return rr
	}

	// Requête Range démarrant à 0 -> doit être comptée (1/2)
	if rr := dlWithRange("bytes=0-3"); rr.Code != http.StatusPartialContent {
		t.Fatalf("range 0-3 = %d, want 206", rr.Code)
	}
	// Requête Range de reprise (ne démarre pas à 0) -> ne doit pas être comptée (reste 1/2)
	if rr := dlWithRange("bytes=4-7"); rr.Code != http.StatusPartialContent {
		t.Fatalf("range 4-7 = %d, want 206", rr.Code)
	}
	// Requête Range=bytes=0- -> doit être comptée (2/2)
	if rr := dlWithRange("bytes=0-"); rr.Code != http.StatusPartialContent {
		t.Fatalf("range 0- = %d, want 206", rr.Code)
	}
	// Limite atteinte : les requêtes suivantes doivent retourner 410 Gone
	if rr := dlWithRange("bytes=0-"); rr.Code != http.StatusGone {
		t.Fatalf("range 0- after limit = %d, want 410", rr.Code)
	}
	if rr := dlWithRange(""); rr.Code != http.StatusGone {
		t.Fatalf("full download after limit = %d, want 410", rr.Code)
	}
}

func TestWebDAVCopyRecursiveSubfolderBlocked(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)
	origin := "http://example.local"

	rec := env.doJSON(t, http.MethodPatch, "/api/v1/admin/webdav", map[string]bool{
		"enabled": true,
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable webdav = %d", rec.Code)
	}

	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/app-passwords", map[string]string{
		"name":     "AuditTest",
		"password": "AlicePassword123!",
	}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("app password = %d: %s", rec.Code, rec.Body.String())
	}
	var ap struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ap)

	davCall := func(method, path, dest string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Host = "example.local"
		req.SetBasicAuth("alice", ap.Secret)
		if dest != "" {
			req.Header.Set("Destination", dest)
		}
		rr := httptest.NewRecorder()
		env.srv.ServeHTTP(rr, req)
		return rr
	}

	if rr := davCall("MKCOL", "/dav/dir1", ""); rr.Code != http.StatusCreated {
		t.Fatalf("mkcol dir1 = %d", rr.Code)
	}
	if rr := davCall("MKCOL", "/dav/dir1/sub", ""); rr.Code != http.StatusCreated {
		t.Fatalf("mkcol dir1/sub = %d", rr.Code)
	}

	// Copie récursive dans un sous-dossier -> 403 Forbidden
	if rr := davCall("COPY", "/dav/dir1", "http://example.local/dav/dir1/sub/copy"); rr.Code != http.StatusForbidden {
		t.Fatalf("copy into subfolder = %d (%s), want 403", rr.Code, rr.Body.String())
	}
	// Copie sur soi-même -> 403 Forbidden
	if rr := davCall("COPY", "/dav/dir1", "http://example.local/dav/dir1"); rr.Code != http.StatusForbidden {
		t.Fatalf("copy onto self = %d (%s), want 403", rr.Code, rr.Body.String())
	}
}

func TestAntivirusAndNotifySSRFBlocked(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)
	origin := "http://example.local"

	// 1. Ping ClamAV vers IMDS bloqué
	rec := env.doJSON(t, http.MethodPost, "/api/v1/admin/antivirus/test", map[string]string{
		"host": "169.254.169.254:3310",
	}, aliceCookies, origin)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("antivirus test IMDS = %d (%s), want 502", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "anti-SSRF") {
		t.Fatalf("expected anti-SSRF error, got %s", rec.Body.String())
	}

	// 2. Notification webhook vers IMDS bloquée
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/notifications", map[string]any{
		"enabled": true,
		"channel": "webhook",
		"url":     "http://169.254.169.254/latest/meta-data/",
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("update notifications = %d: %s", rec.Code, rec.Body.String())
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/notifications/test", nil, aliceCookies, origin)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("notify test IMDS = %d (%s), want 502", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "anti-SSRF") {
		t.Fatalf("expected anti-SSRF error, got %s", rec.Body.String())
	}
}
