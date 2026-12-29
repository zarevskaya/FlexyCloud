package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cloud/internal/auth"
	"cloud/internal/db"
)

func TestSecurityHardeningTOTPEncryptedAndWallpaperReset(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)
	origin := "http://example.local"

	// 1. Setup 2FA TOTP -> le secret stocké en base doit être chiffré en AES-256-GCM ("v1:...")
	rec := env.doJSON(t, http.MethodPost, "/api/v1/account/totp/setup", map[string]string{
		"password": "AlicePassword123!",
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp setup = %d (%s)", rec.Code, rec.Body.String())
	}
	var setupResp struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupResp)
	if setupResp.Secret == "" {
		t.Fatal("secret TOTP vide")
	}

	u, err := env.repo.GetUserByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u.TOTPSecret == nil || !strings.HasPrefix(*u.TOTPSecret, "v1:") {
		t.Fatalf("totp_secret devrait être chiffré (préfixe v1:), reçu %v", u.TOTPSecret)
	}
	if *u.TOTPSecret == setupResp.Secret {
		t.Fatal("totp_secret ne doit pas être stocké en clair")
	}

	// Activation avec un code valide dérivé du secret en clair
	prevCode, err := auth.ComputeTOTPCode(setupResp.Secret, time.Now().Unix()/30-1)
	if err != nil {
		t.Fatalf("ComputeTOTPCode: %v", err)
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/totp/enable", map[string]string{
		"code": prevCode,
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp enable = %d (%s)", rec.Code, rec.Body.String())
	}

	// Connexion avec le secret chiffré en base
	curCode, err := auth.ComputeTOTPCode(setupResp.Secret, time.Now().Unix()/30)
	if err != nil {
		t.Fatalf("ComputeTOTPCode cur: %v", err)
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "AlicePassword123!",
		"otp":      curCode,
	}, nil, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("login with encrypted TOTP = %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Suppression du fond d'écran de connexion -> login_background revient à "aurora"
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/admin/branding/wallpaper", nil, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete login wallpaper = %d (%s)", rec.Code, rec.Body.String())
	}
	kv, err := env.repo.GetAppSettings(context.Background())
	if err != nil {
		t.Fatalf("GetAppSettings: %v", err)
	}
	if kv["login_background"] != "aurora" {
		t.Fatalf("attendait login_background=aurora, reçu %q", kv["login_background"])
	}
}

func TestAdminHotSQLiteBackup(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)
	origin := "http://example.local"

	// Un utilisateur standard ne doit pas pouvoir télécharger la base
	rec := env.doJSON(t, http.MethodPost, "/api/v1/admin/backup/db", nil, bobCookies, origin)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("backup bob = %d, want 403", rec.Code)
	}

	// L'administrateur obtient un snapshot SQLite valide à chaud
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/backup/db", nil, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("backup alice = %d (%s)", rec.Code, rec.Body.String())
	}
	raw := rec.Body.Bytes()
	if !bytes.HasPrefix(raw, []byte("SQLite format 3\x00")) {
		t.Fatalf("en-tête SQLite invalide (%d octets)", len(raw))
	}

	// Vérifie que la sauvegarde est directement ouvrable et contient bien les utilisateurs
	snapPath := filepath.Join(t.TempDir(), "restored.db")
	if err := os.WriteFile(snapPath, raw, 0o600); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	snapRepo, err := db.Open(context.Background(), snapPath)
	if err != nil {
		t.Fatalf("open snapshot db: %v", err)
	}
	defer snapRepo.Close()

	u, err := snapRepo.GetUserByUsername(context.Background(), "alice")
	if err != nil || u.Role != "admin" {
		t.Fatalf("utilisateur alice introuvable dans la sauvegarde: u=%+v err=%v", u, err)
	}
}
