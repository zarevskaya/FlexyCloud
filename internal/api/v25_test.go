package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"cloud/internal/auth"
	"cloud/internal/db"
)

func TestV25PublicSharesPasswordLimitsAndFolderIDOR(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// Upload un fichier public à partager et un fichier privé hors du dossier partagé
	upSecret := env.uploadFile(t, "prive.txt", []byte("NE-DOIT-PAS-FUITER"), "", aliceCookies)
	var privateFile db.FileRecord
	_ = json.Unmarshal(upSecret.Body.Bytes(), &privateFile)

	rec := env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Photos"}, aliceCookies, "http://example.local")
	var folder db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &folder)

	upShared := env.uploadFile(t, "vacances.txt", []byte("soleil-2026"), folder.ID, aliceCookies)
	var sharedFile db.FileRecord
	_ = json.Unmarshal(upShared.Body.Bytes(), &sharedFile)

	// 1. Partage de fichier protégé par mot de passe et limité à 2 téléchargements
	rec = env.doJSON(t, http.MethodPost, "/api/v1/shares", map[string]any{
		"kind":           "file",
		"id":             sharedFile.ID,
		"password":       "Secret2026!",
		"expiresInHours": 24,
		"maxDownloads":   2,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create share = %d (%s)", rec.Code, rec.Body.String())
	}
	var sh db.Share
	_ = json.Unmarshal(rec.Body.Bytes(), &sh)
	if !sh.HasPassword || sh.Token == "" {
		t.Fatalf("unexpected share: %+v", sh)
	}

	// Sans session ni cookie : infos verrouillées, download 401
	rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+sh.Token, nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("public info = %d", rec.Code)
	}
	var info struct {
		Unlocked bool `json:"unlocked"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if info.Unlocked {
		t.Fatalf("expected share to be locked")
	}
	rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+sh.Token+"/download", nil, nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("locked download = %d, want 401", rec.Code)
	}

	// Mauvais mot de passe -> 401
	rec = env.doJSON(t, http.MethodPost, "/api/v1/public/shares/"+sh.Token+"/unlock", map[string]string{
		"password": "wrong",
	}, nil, "http://example.local")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong share password = %d, want 401", rec.Code)
	}

	// Bon mot de passe -> 200 + cookie HttpOnly
	rec = env.doJSON(t, http.MethodPost, "/api/v1/public/shares/"+sh.Token+"/unlock", map[string]string{
		"password": "Secret2026!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock share = %d (%s)", rec.Code, rec.Body.String())
	}
	shareCookies := rec.Result().Cookies()
	if len(shareCookies) == 0 || !shareCookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly share cookie")
	}

	// Téléchargements #1 et #2 OK, puis #3 -> 410 Gone
	for i := 1; i <= 2; i++ {
		rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+sh.Token+"/download", nil, shareCookies, "")
		if rec.Code != http.StatusOK || rec.Body.String() != "soleil-2026" {
			t.Fatalf("download #%d = %d %q", i, rec.Code, rec.Body.String())
		}
	}
	rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+sh.Token+"/download", nil, shareCookies, "")
	if rec.Code != http.StatusGone {
		t.Fatalf("download #3 = %d, want 410 Gone", rec.Code)
	}

	// 2. Partage de dossier : ZIP streaming OK, fichier interne OK, fichier hors dossier -> 404 (anti-IDOR)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/shares", map[string]any{
		"kind": "folder",
		"id":   folder.ID,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder share = %d", rec.Code)
	}
	var fShare db.Share
	_ = json.Unmarshal(rec.Body.Bytes(), &fShare)

	// ZIP public
	rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+fShare.Token+"/download", nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("public folder zip = %d", rec.Code)
	}
	if _, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len())); err != nil {
		t.Fatalf("invalid public zip: %v", err)
	}
	// Fichier interne OK
	rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+fShare.Token+"/download?file_id="+sharedFile.ID, nil, nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "soleil-2026" {
		t.Fatalf("public folder inner file = %d", rec.Code)
	}
	// Tentative IDOR sur un fichier hors du dossier partagé -> 404
	rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+fShare.Token+"/download?file_id="+privateFile.ID, nil, nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR private file via folder share = %d, want 404", rec.Code)
	}

	// Bob ne peut pas révoquer le partage d'Alice
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/shares/"+fShare.ID, nil, bobCookies, "http://example.local")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR delete share = %d, want 404", rec.Code)
	}

	// Alice révoque -> 404 sur le lien public
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/shares/"+fShare.ID, nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete share = %d", rec.Code)
	}
	rec = env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+fShare.Token, nil, nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("revoked share = %d, want 404", rec.Code)
	}
}

func TestV25AdminUsersAndQuotas(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// Un utilisateur normal reçoit 403 sur /api/v1/admin/users
	rec := env.doJSON(t, http.MethodGet, "/api/v1/admin/users", nil, bobCookies, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin list users = %d, want 403", rec.Code)
	}

	// Alice (admin) crée Claire avec un quota strict de 20 octets
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"username":   "claire",
		"password":   "ClairePassword123!",
		"role":       "user",
		"quotaBytes": 20,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin create user = %d (%s)", rec.Code, rec.Body.String())
	}
	var claire db.User
	_ = json.Unmarshal(rec.Body.Bytes(), &claire)

	// Claire se connecte : upload 10 octets OK, puis 15 octets refusé (413 quota)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "claire",
		"password": "ClairePassword123!",
	}, nil, "http://example.local")
	claireCookies := rec.Result().Cookies()

	up1 := env.uploadFile(t, "ok.txt", []byte("0123456789"), "", claireCookies)
	if up1.Code != http.StatusCreated {
		t.Fatalf("claire 10B upload = %d", up1.Code)
	}
	var f1 db.FileRecord
	_ = json.Unmarshal(up1.Body.Bytes(), &f1)
	dbF1, _ := env.repo.GetFile(context.Background(), claire.ID, f1.ID)

	up2 := env.uploadFile(t, "trop.txt", []byte("0123456789ABCDE"), "", claireCookies)
	if up2.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("claire over-quota upload = %d, want 413", up2.Code)
	}

	// Alice ne peut pas se rétrograder (dernier admin) ni se supprimer
	alice, _ := env.repo.GetUserByUsername(context.Background(), "alice")
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/users/"+alice.ID, map[string]any{"role": "user"}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("demote last admin = %d, want 400", rec.Code)
	}
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/admin/users/"+alice.ID, nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self delete admin = %d, want 400", rec.Code)
	}

	// Suppression de Claire -> ses blobs physiques disparaissent du disque
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/admin/users/"+claire.ID, nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete claire = %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := env.store.Stat(context.Background(), dbF1.StorageKey); err == nil {
		t.Fatalf("expected claire's blob %s to be removed on user delete", dbF1.StorageKey)
	}
}

func TestV25AccountPasswordSessionsAndTOTP(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceSession1, _ := setupAliceAndBob(t, env)

	// Ouvrir une 2e session pour Alice
	rec := env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "AlicePassword123!",
	}, nil, "http://example.local")
	aliceSession2 := rec.Result().Cookies()

	// Lister les sessions -> 2 sessions actives
	rec = env.doJSON(t, http.MethodGet, "/api/v1/account/sessions", nil, aliceSession1, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list sessions = %d", rec.Code)
	}
	var sessResp struct {
		Sessions []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"sessions"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sessResp)
	if len(sessResp.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(sessResp.Sessions))
	}

	// Changer le mot de passe depuis session1 -> révoque session2, garde session1
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/password", map[string]string{
		"currentPassword": "AlicePassword123!",
		"newPassword":     "AliceNewPassword456!",
	}, aliceSession1, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("change password = %d (%s)", rec.Code, rec.Body.String())
	}
	if r := env.doJSON(t, http.MethodGet, "/api/v1/auth/me", nil, aliceSession2, ""); r.Code != http.StatusUnauthorized {
		t.Fatalf("session2 after password change = %d, want 401", r.Code)
	}
	if r := env.doJSON(t, http.MethodGet, "/api/v1/auth/me", nil, aliceSession1, ""); r.Code != http.StatusOK {
		t.Fatalf("session1 after password change = %d, want 200", r.Code)
	}

	// Configuration 2FA TOTP
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/totp/setup", map[string]string{
		"password": "AliceNewPassword456!",
	}, aliceSession1, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("totp setup = %d (%s)", rec.Code, rec.Body.String())
	}
	var setupResp struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupResp)

	// Activation avec un code TOTP valide du pas précédent (pour éviter collision de rejeu avec login sur le pas courant)
	prevCode, err := auth.ComputeTOTPCode(setupResp.Secret, time.Now().Unix()/30-1)
	if err != nil {
		t.Fatalf("ComputeTOTPCode: %v", err)
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/totp/enable", map[string]string{
		"code": prevCode,
	}, aliceSession1, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("totp enable = %d (%s)", rec.Code, rec.Body.String())
	}
	var enableResp struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &enableResp)
	if len(enableResp.RecoveryCodes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %d", len(enableResp.RecoveryCodes))
	}

	// Connexion sans OTP -> 401 totpRequired: true
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "AliceNewPassword456!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login without otp = %d, want 401", rec.Code)
	}
	var needOTP struct {
		TOTPRequired bool `json:"totpRequired"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &needOTP)
	if !needOTP.TOTPRequired {
		t.Fatalf("expected totpRequired: true")
	}

	// Connexion avec code TOTP du pas courant -> 200
	curCode, _ := auth.ComputeTOTPCode(setupResp.Secret, time.Now().Unix()/30)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "AliceNewPassword456!",
		"otp":      curCode,
	}, nil, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("login with valid otp = %d (%s)", rec.Code, rec.Body.String())
	}

	// Rejeu immédiat du même code TOTP -> 401
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "AliceNewPassword456!",
		"otp":      curCode,
	}, nil, "http://example.local")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed otp = %d, want 401", rec.Code)
	}

	// Connexion avec un code de secours -> 200, puis réutilisation du même code -> 401
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "AliceNewPassword456!",
		"otp":      enableResp.RecoveryCodes[0],
	}, nil, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("login with recovery code = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "AliceNewPassword456!",
		"otp":      enableResp.RecoveryCodes[0],
	}, nil, "http://example.local")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reused recovery code = %d, want 401", rec.Code)
	}

	// Désactivation 2FA avec un autre code de secours -> 200
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/totp/disable", map[string]string{
		"password": "AliceNewPassword456!",
		"code":     enableResp.RecoveryCodes[1],
	}, aliceSession1, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("totp disable = %d (%s)", rec.Code, rec.Body.String())
	}
}
