package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"cloud/internal/api"
)

func TestV6VersionLimitsBackupAndAntivirus(t *testing.T) {
	env := newTestEnv(t, 10<<20)
	origin := "http://example.local"

	// Setup admin
	rec := env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "admin",
		"password": "SuperSecretPass123!",
	}, nil, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()

	// 1. Version dans /api/v1/health
	rec = env.doJSON(t, http.MethodGet, "/api/v1/health", nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("health = %d", rec.Code)
	}
	var health map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &health)
	if health["version"] != api.AppVersion {
		t.Fatalf("health version = %v, want %s", health["version"], api.AppVersion)
	}

	// 2. Préférences étendues (mise en page, clic Mes fichiers, previews, corbeille)
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
		"filesLayout":        "split",
		"filesClickBehavior": "root",
		"showPreviews":       false,
		"trashAutoEmpty":     false,
		"trashRetentionDays": 14,
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch preferences = %d: %s", rec.Code, rec.Body.String())
	}
	var prefs api.UserPreferences
	_ = json.Unmarshal(rec.Body.Bytes(), &prefs)
	if prefs.FilesLayout != "split" || prefs.FilesClickBehavior != "root" || prefs.ShowPreviews || prefs.TrashAutoEmpty || prefs.TrashRetentionDays != 14 {
		t.Fatalf("unexpected prefs: %+v", prefs)
	}

	// 3. Limites dynamiques admin (max_upload_mb + corbeille par défaut)
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/limits", map[string]any{
		"maxUploadMB":               1024,
		"defaultTrashRetentionDays": 45,
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch limits = %d: %s", rec.Code, rec.Body.String())
	}
	var lim map[string]int
	_ = json.Unmarshal(rec.Body.Bytes(), &lim)
	if lim["maxUploadMB"] != 1024 || lim["defaultTrashRetentionDays"] != 45 {
		t.Fatalf("unexpected limits: %+v", lim)
	}

	// 4. Sauvegarde chiffrée (AES-256-GCM + Argon2id) + refus mauvais mot de passe + restauration
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/backup/config", map[string]any{
		"passphrase": "BackupStrongPassword!42",
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("export config backup = %d: %s", rec.Code, rec.Body.String())
	}
	backupRaw := rec.Body.String()

	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/backup/restore", map[string]any{
		"passphrase": "WrongPassword123!",
		"backup":     backupRaw,
	}, cookies, origin)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on wrong passphrase, got %d", rec.Code)
	}

	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/backup/restore", map[string]any{
		"passphrase": "BackupStrongPassword!42",
		"backup":     backupRaw,
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore config backup = %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Antivirus & Notifications config (opt-in)
	rec = env.doJSON(t, http.MethodGet, "/api/v1/admin/antivirus", nil, cookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get antivirus = %d", rec.Code)
	}
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/antivirus", map[string]any{
		"enabled":      false,
		"host":         "clamav:3310",
		"schedule":     "daily",
		"scheduleHour": 4,
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch antivirus = %d: %s", rec.Code, rec.Body.String())
	}

	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/notifications", map[string]any{
		"enabled":        true,
		"channel":        "ntfy",
		"url":            "https://ntfy.sh/test-flexycloud",
		"token":          "secret-token",
		"alertAntivirus": true,
	}, cookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch notifications = %d: %s", rec.Code, rec.Body.String())
	}

	// 6. Restauration depuis le wizard d'installation sur une nouvelle instance vierge
	env2 := newTestEnv(t, 10<<20)
	rec = env2.doJSON(t, http.MethodPost, "/api/v1/auth/setup/restore", map[string]any{
		"code":       env2.setupCode,
		"passphrase": "BackupStrongPassword!42",
		"backup":     backupRaw,
	}, nil, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup restore = %d: %s", rec.Code, rec.Body.String())
	}
}
