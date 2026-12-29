package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cloud/internal/db"
)

func TestV4AuditLogAndScopeIsolation(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// 1. Générer un échec de connexion + un partage + un accès public
	env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "alice",
		"password": "WrongPassword123!",
	}, nil, "http://example.local")

	up := env.uploadFile(t, "rapport.txt", []byte("contenu"), "", aliceCookies)
	var file db.FileRecord
	_ = json.Unmarshal(up.Body.Bytes(), &file)

	shRec := env.doJSON(t, http.MethodPost, "/api/v1/shares", map[string]any{
		"kind": "file",
		"id":   file.ID,
	}, aliceCookies, "http://example.local")
	var sh db.Share
	_ = json.Unmarshal(shRec.Body.Bytes(), &sh)
	env.doJSON(t, http.MethodGet, "/api/v1/public/shares/"+sh.Token+"/download", nil, nil, "")

	// 2. Alice (admin) en scope=all voit auth.setup, auth.login (ok et échec), share.create, share.access
	rec := env.doJSON(t, http.MethodGet, "/api/v1/account/audit?scope=all", nil, aliceCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin audit = %d (%s)", rec.Code, rec.Body.String())
	}
	var adminResp struct {
		Scope   string          `json:"scope"`
		Entries []db.AuditEntry `json:"entries"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminResp)
	if adminResp.Scope != "all" {
		t.Fatalf("scope = %q, want all", adminResp.Scope)
	}
	seenActions := map[string]bool{}
	seenFailedLogin := false
	for _, e := range adminResp.Entries {
		seenActions[e.Action] = true
		if e.Action == "auth.login" && !e.OK {
			seenFailedLogin = true
		}
	}
	for _, want := range []string{"auth.setup", "auth.login", "share.create", "share.access"} {
		if !seenActions[want] {
			t.Fatalf("missing audit action %q in %+v", want, seenActions)
		}
	}
	if !seenFailedLogin {
		t.Fatalf("expected failed login entry in global audit log")
	}

	// 3. Bob (non-admin) demandant scope=all ne reçoit QUE scope=self et aucune entrée d'Alice
	rec = env.doJSON(t, http.MethodGet, "/api/v1/account/audit?scope=all", nil, bobCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("bob audit = %d", rec.Code)
	}
	var bobResp struct {
		Scope   string          `json:"scope"`
		Entries []db.AuditEntry `json:"entries"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobResp)
	if bobResp.Scope != "self" {
		t.Fatalf("bob scope = %q, want self", bobResp.Scope)
	}
	for _, e := range bobResp.Entries {
		if e.Username == "alice" || e.Action == "share.create" {
			t.Fatalf("bob saw alice's audit entry: %+v", e)
		}
	}
}

func TestV4AutoTrashPurgeAndSecurityHardening(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)

	// 1. Vérifier les permissions 0600 sur cloud.db
	alice, _ := env.repo.GetUserByUsername(context.Background(), "alice")
	st, err := os.Stat(filepath.Join(env.dir, "cloud.db"))
	if err != nil {
		t.Fatalf("stat cloud.db: %v", err)
	}
	if perm := st.Mode().Perm(); perm != 0o600 {
		t.Fatalf("cloud.db perm = %04o, want 0600", perm)
	}

	// Vérifier que RunMaintenance ne purge rien pour des éléments récents
	if purged := env.srv.RunMaintenance(context.Background()); purged != 0 {
		t.Fatalf("RunMaintenance purged %d recent blobs, want 0", purged)
	}

	// 2. Tester PurgeExpiredTrash : un fichier expiré est supprimé du disque, un fichier récent reste
	upOld := env.uploadFile(t, "vieux.txt", []byte("vieux-contenu"), "", aliceCookies)
	var fOld db.FileRecord
	_ = json.Unmarshal(upOld.Body.Bytes(), &fOld)
	dbOld, _ := env.repo.GetFile(context.Background(), alice.ID, fOld.ID)

	upFresh := env.uploadFile(t, "recent.txt", []byte("recent-contenu"), "", aliceCookies)
	var fFresh db.FileRecord
	_ = json.Unmarshal(upFresh.Body.Bytes(), &fFresh)
	dbFresh, _ := env.repo.GetFile(context.Background(), alice.ID, fFresh.ID)

	env.doJSON(t, http.MethodDelete, "/api/v1/files/"+fOld.ID, nil, aliceCookies, "http://example.local")
	env.doJSON(t, http.MethodDelete, "/api/v1/files/"+fFresh.ID, nil, aliceCookies, "http://example.local")

	// Purge avec un cutoff futur pour vérifier que PurgeExpiredTrash supprime bien la cible et renvoie sa clé
	// D'abord cutoff passé (hier) -> rien ne doit être purgé
	keysNone, err := env.repo.PurgeExpiredTrash(context.Background(), time.Now().Add(-24*time.Hour).Unix())
	if err != nil || len(keysNone) != 0 {
		t.Fatalf("expected 0 purged keys for past cutoff, got %d err=%v", len(keysNone), err)
	}
	if _, err := env.store.Stat(context.Background(), dbOld.StorageKey); err != nil {
		t.Fatalf("blob should still exist: %v", err)
	}

	// Ensuite cutoff futur (+1h) -> les 2 fichiers en corbeille sont purgés
	keysAll, err := env.repo.PurgeExpiredTrash(context.Background(), time.Now().Add(time.Hour).Unix())
	if err != nil || len(keysAll) != 2 {
		t.Fatalf("expected 2 purged keys, got %d err=%v", len(keysAll), err)
	}
	_ = dbFresh

	// 3. Rate-limit sur changement de mot de passe (5 échecs -> 6e renvoie 429)
	for i := 0; i < 5; i++ {
		r := env.doJSON(t, http.MethodPost, "/api/v1/account/password", map[string]string{
			"currentPassword": "WrongPassword123!",
			"newPassword":     "NewStrongPassword123!",
		}, aliceCookies, "http://example.local")
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("bad password attempt #%d = %d, want 401", i+1, r.Code)
		}
	}
	r6 := env.doJSON(t, http.MethodPost, "/api/v1/account/password", map[string]string{
		"currentPassword": "WrongPassword123!",
		"newPassword":     "NewStrongPassword123!",
	}, aliceCookies, "http://example.local")
	if r6.Code != http.StatusTooManyRequests {
		t.Fatalf("6th password attempt = %d, want 429", r6.Code)
	}
}
