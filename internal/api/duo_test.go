package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cloud/internal/api"
	"cloud/internal/auth"
	"cloud/internal/config"
	"cloud/internal/db"
	"cloud/internal/storage"
)

func TestWebDAVOptInAppPasswordsAndLifecycle(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	davCall := func(method, path string, body []byte, user, pass string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		}
		req := httptest.NewRequest(method, "http://example.local"+path, rdr)
		if user != "" {
			req.SetBasicAuth(user, pass)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		return rec
	}

	// 1. Par défaut, WebDAV est STRICTEMENT désactivé → 404 (pas un service d'office)
	rec := davCall("OPTIONS", "/dav/", nil, "", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("WebDAV désactivé par défaut: attendu 404, reçu %d", rec.Code)
	}

	// 2. Un utilisateur non-admin ne peut pas activer WebDAV → 403
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/webdav", map[string]bool{
		"enabled": true,
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("toggle WebDAV par bob: attendu 403, reçu %d", rec.Code)
	}

	// 3. Créer un mot de passe d'application exige le mot de passe du compte
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/app-passwords", map[string]string{
		"name":     "Mon PC",
		"password": "MauvaisPassword!",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("création app password mauvais mdp: attendu 401, reçu %d", rec.Code)
	}

	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/app-passwords", map[string]string{
		"name":     "MacBook Finder",
		"password": "AlicePassword123!",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("création app password: attendu 201, reçu %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Item struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Prefix string `json:"prefix"`
		} `json:"item"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode app password: %v", err)
	}
	if created.Item.ID == "" || !strings.HasPrefix(created.Secret, "cld_") {
		t.Fatalf("réponse création invalide: %+v", created)
	}

	// 4. Même avec un app password valide, WebDAV reste 404 tant que non activé dans Paramètres
	rec = davCall("PROPFIND", "/dav/", nil, "alice", created.Secret, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("WebDAV toujours désactivé: attendu 404, reçu %d", rec.Code)
	}

	// 5. Alice (admin) active WebDAV dans les paramètres
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/webdav", map[string]bool{
		"enabled": true,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("activation WebDAV: attendu 200, reçu %d", rec.Code)
	}

	// 6. Le mot de passe principal du compte est REFUSÉ sur WebDAV (401)
	rec = davCall("PROPFIND", "/dav/", nil, "alice", "AlicePassword123!", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mdp principal sur WebDAV: attendu 401, reçu %d", rec.Code)
	}

	// 7. Cycle complet WebDAV avec app password : OPTIONS, MKCOL, PUT, PROPFIND, GET, COPY, MOVE, LOCK/UNLOCK, DELETE
	rec = davCall("OPTIONS", "/dav/", nil, "alice", created.Secret, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("DAV"), "1") {
		t.Fatalf("OPTIONS: code=%d DAV=%q", rec.Code, rec.Header().Get("DAV"))
	}

	rec = davCall("MKCOL", "/dav/Documents", nil, "alice", created.Secret, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("MKCOL: attendu 201, reçu %d", rec.Code)
	}

	rec = davCall(http.MethodPut, "/dav/Documents/note.md", []byte("# Bonjour WebDAV\n"), "alice", created.Secret, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT création: attendu 201, reçu %d", rec.Code)
	}

	rec = davCall(http.MethodPut, "/dav/Documents/note.md", []byte("# Mis à jour\n"), "alice", created.Secret, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("PUT écrasement: attendu 204, reçu %d", rec.Code)
	}

	rec = davCall(http.MethodGet, "/dav/Documents/note.md", nil, "alice", created.Secret, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "# Mis à jour\n" {
		t.Fatalf("GET: code=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = davCall("PROPFIND", "/dav/Documents/", nil, "alice", created.Secret, map[string]string{"Depth": "1"})
	if rec.Code != http.StatusMultiStatus || !strings.Contains(rec.Body.String(), "note.md") {
		t.Fatalf("PROPFIND: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = davCall("PROPFIND", "/dav/", nil, "alice", created.Secret, map[string]string{"Depth": "infinity"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PROPFIND infinity: attendu 403, reçu %d", rec.Code)
	}

	rec = davCall("COPY", "/dav/Documents/note.md", nil, "alice", created.Secret, map[string]string{
		"Destination": "http://example.local/dav/Documents/copie.md",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("COPY: attendu 201, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	rec = davCall("MOVE", "/dav/Documents/copie.md", nil, "alice", created.Secret, map[string]string{
		"Destination": "http://example.local/dav/Documents/renomme.md",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("MOVE: attendu 201, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	rec = davCall("LOCK", "/dav/Documents/renomme.md", nil, "alice", created.Secret, nil)
	lockTok := rec.Header().Get("Lock-Token")
	if rec.Code != http.StatusOK || lockTok == "" {
		t.Fatalf("LOCK: code=%d token=%q", rec.Code, lockTok)
	}

	rec = davCall("UNLOCK", "/dav/Documents/renomme.md", nil, "alice", created.Secret, map[string]string{"Lock-Token": lockTok})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("UNLOCK: attendu 204, reçu %d", rec.Code)
	}

	rec = davCall(http.MethodDelete, "/dav/Documents/renomme.md", nil, "alice", created.Secret, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: attendu 204, reçu %d", rec.Code)
	}

	// 8. Bob ne peut pas révoquer le mot de passe d'application d'Alice (anti-IDOR)
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/account/app-passwords/"+created.Item.ID, nil, bobCookies, "http://example.local")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("révocation app password par bob: attendu 404, reçu %d", rec.Code)
	}

	// 9. Alice révoque son mot de passe d'application → accès immédiatement coupé (401)
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/account/app-passwords/"+created.Item.ID, nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE app password: attendu 200, reçu %d", rec.Code)
	}

	rec = davCall("PROPFIND", "/dav/", nil, "alice", created.Secret, map[string]string{"Depth": "0"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("après révocation app password: attendu 401, reçu %d", rec.Code)
	}

	// 10. Désactivation WebDAV dans les paramètres → retour strict à 404
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/webdav", map[string]bool{
		"enabled": false,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("désactivation WebDAV: attendu 200, reçu %d", rec.Code)
	}

	rec = davCall("OPTIONS", "/dav/", nil, "alice", created.Secret, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("après désactivation WebDAV: attendu 404, reçu %d", rec.Code)
	}
}

func TestFavoritesAndPWAManifest(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// Manifeste PWA
	req := httptest.NewRequest(http.MethodGet, "http://example.local/manifest.webmanifest", nil)
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/manifest+json") {
		t.Fatalf("manifest invalide: code=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var manifest map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest["display"] != "standalone" {
		t.Fatalf("manifest display attendu standalone, reçu %v", manifest["display"])
	}

	// Crée un dossier + un fichier texte pour Alice et les passe en favoris
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Projets"}, aliceCookies, "http://example.local")
	var folder struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &folder)

	rec = env.doJSON(t, http.MethodPost, "/api/v1/files/text", map[string]any{
		"name":     "todo.md",
		"folderId": folder.ID,
		"content":  "- [ ] Tester les favoris\n",
	}, aliceCookies, "http://example.local")
	var file struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &file)

	// Anti-IDOR : Bob ne peut pas mettre en favori le fichier d'Alice
	rec = env.doJSON(t, http.MethodPut, "/api/v1/files/"+file.ID+"/star", map[string]bool{"starred": true}, bobCookies, "http://example.local")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("star par bob: attendu 404, reçu %d", rec.Code)
	}

	// Alice épingle son dossier et son fichier
	rec = env.doJSON(t, http.MethodPut, "/api/v1/folders/"+folder.ID+"/star", map[string]bool{"starred": true}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("star folder: attendu 200, reçu %d", rec.Code)
	}
	rec = env.doJSON(t, http.MethodPut, "/api/v1/files/"+file.ID+"/star", map[string]bool{"starred": true}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("star file: attendu 200, reçu %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/favorites", nil)
	for _, c := range aliceCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var favs struct {
		Folders     []struct{ ID string } `json:"folders"`
		Files       []struct{ ID string } `json:"files"`
		FolderPaths map[string]string     `json:"folderPaths"`
		Count       int                   `json:"count"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &favs)

	if favs.Count != 2 || len(favs.Folders) != 1 || len(favs.Files) != 1 {
		t.Fatalf("favoris inattendus: %+v", favs)
	}
	if favs.FolderPaths[folder.ID] != "/Projets" {
		t.Fatalf("folderPath attendu /Projets, reçu %q", favs.FolderPaths[folder.ID])
	}

	// Retire l'étoile du fichier
	rec = env.doJSON(t, http.MethodPut, "/api/v1/files/"+file.ID+"/star", map[string]bool{"starred": false}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("unstar file: attendu 200, reçu %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/favorites", nil)
	for _, c := range aliceCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var favs2 struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &favs2)
	if favs2.Count != 1 {
		t.Fatalf("après retrait étoile: attendu 1, reçu %d", favs2.Count)
	}
}

func TestStrictDomainHostCheck(t *testing.T) {
	dir := t.TempDir()
	repo, err := db.Open(context.Background(), filepath.Join(dir, "cloud.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer repo.Close()
	store, err := storage.NewLocal(filepath.Join(dir, "storage"))
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}
	authMgr, err := auth.NewManager(context.Background(), repo, auth.NewLocalProvider(repo), 24, 60, true)
	if err != nil {
		t.Fatalf("auth.NewManager: %v", err)
	}
	srv := api.NewServer(config.Config{
		Port:           8080,
		DataDir:        dir,
		Domain:         "cloud.example.com",
		MaxUploadBytes: 1 << 20,
	}, repo, store, authMgr, slog.New(slog.NewTextHandler(io.Discard, nil)))

	// 1. Healthcheck sur 127.0.0.1 toujours autorisé
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/v1/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthcheck localhost: attendu 200, reçu %d", rec.Code)
	}

	// 2. Navigation navigateur via IP directe → 308 vers https://DOMAIN
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.50:8080/mon-chemin", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != "https://cloud.example.com/mon-chemin" {
		t.Fatalf("redirect hors domaine: code=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// 3. Requête API sur un autre Host → 421 Misdirected Request
	req = httptest.NewRequest(http.MethodGet, "http://evil.example.com/api/v1/auth/status", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("API hors domaine: attendu 421, reçu %d", rec.Code)
	}

	// 4. Requête API sur le bon DOMAIN → 200 OK
	req = httptest.NewRequest(http.MethodGet, "https://cloud.example.com/api/v1/auth/status", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("API sur bon domaine: attendu 200, reçu %d", rec.Code)
	}
}
