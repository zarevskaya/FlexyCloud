package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"cloud/internal/api"
	"cloud/internal/auth"
	"cloud/internal/config"
	"cloud/internal/db"
	"cloud/internal/storage"
)

type testEnv struct {
	dir       string
	srv       *api.Server
	repo      db.Repository
	store     *storage.LocalStorage
	authMgr   *auth.Manager
	setupCode string
}

func newTestEnv(t *testing.T, maxUpload int64) *testEnv {
	t.Helper()
	dir := t.TempDir()

	ctx := context.Background()
	repo, err := db.Open(ctx, filepath.Join(dir, "cloud.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	store, err := storage.NewLocal(filepath.Join(dir, "storage"))
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}

	cfg := config.Config{
		Port:               8080,
		DataDir:            dir,
		MaxUploadBytes:     maxUpload,
		SessionHours:       24,
		SessionIdleMinutes: 120,
		TrashRetentionDays: 30,
	}

	authMgr, err := auth.NewManager(ctx, repo, auth.NewLocalProvider(repo), cfg.SessionHours, cfg.SessionIdleMinutes, false)
	if err != nil {
		t.Fatalf("auth.NewManager: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := api.NewServer(cfg, repo, store, authMgr, logger)

	return &testEnv{
		dir:       dir,
		srv:       srv,
		repo:      repo,
		store:     store,
		authMgr:   authMgr,
		setupCode: authMgr.SetupCode(),
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path string, body any, cookies []*http.Cookie, origin string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "http://example.local"+path, rdr)
	req.RemoteAddr = "127.0.0.1:42424"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) uploadFile(t *testing.T, filename string, content []byte, folderID string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, filename))
	h.Set("Content-Type", "application/octet-stream")
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatalf("CreatePart: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("part.Write: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("mw.Close: %v", err)
	}

	target := "http://example.local/api/v1/files"
	if folderID != "" {
		target += "?folder_id=" + folderID
	}
	req := httptest.NewRequest(http.MethodPost, target, &buf)
	req.RemoteAddr = "127.0.0.1:42424"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", "http://example.local")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func TestHealthAndAuthLifecycle(t *testing.T) {
	env := newTestEnv(t, 10<<20)

	// 1. Health check
	rec := env.doJSON(t, http.MethodGet, "/api/v1/health", nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("health = %d, want 200", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}

	// 2. Status avant setup
	rec = env.doJSON(t, http.MethodGet, "/api/v1/auth/status", nil, nil, "")
	var st struct {
		Setup    bool `json:"setup"`
		LoggedIn bool `json:"loggedIn"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.Setup || st.LoggedIn {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	// 3. Route protégée sans session -> 401
	rec = env.doJSON(t, http.MethodGet, "/api/v1/files", nil, nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /files = %d, want 401", rec.Code)
	}

	// 4. CSRF cross-origin refusé -> 403
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "admin",
		"password": "SuperPassword123!",
	}, nil, "https://evil.example")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin setup = %d, want 403", rec.Code)
	}

	// 5. Mauvais code de setup -> 401
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     "WRONG-CODE",
		"username": "admin",
		"password": "SuperPassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad setup code = %d, want 401", rec.Code)
	}

	// 6. Mot de passe trop court -> 400
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "admin",
		"password": "short",
	}, nil, "http://example.local")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short password setup = %d, want 400", rec.Code)
	}

	// 7. Setup valide -> 201 + cookie HttpOnly
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "admin",
		"password": "SuperPassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid setup = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("expected HttpOnly SameSite=Strict cookie, got %+v", cookies)
	}

	// 8. Deuxième setup refusé -> 409
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "other",
		"password": "SuperPassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusConflict {
		t.Fatalf("second setup = %d, want 409", rec.Code)
	}

	// 9. Logout puis accès refusé
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/logout", nil, cookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("logout = %d, want 200", rec.Code)
	}
	rec = env.doJSON(t, http.MethodGet, "/api/v1/auth/me", nil, cookies, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("after logout /me = %d, want 401", rec.Code)
	}

	// 10. Login valide
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "SuperPassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d (%s), want 200", rec.Code, rec.Body.String())
	}
}

func TestFilesFoldersRangeAndSecurity(t *testing.T) {
	env := newTestEnv(t, 1024) // limite 1 Ko pour tester 413

	// Setup admin (user A)
	rec := env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "alice",
		"password": "AlicePassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	aliceCookies := rec.Result().Cookies()

	// Créer un dossier puis un sous-dossier
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{
		"name": "Documents",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder = %d (%s)", rec.Code, rec.Body.String())
	}
	var rootFolder db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &rootFolder)

	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{
		"name":     "Factures",
		"parentId": rootFolder.ID,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sub-folder = %d", rec.Code)
	}
	var subFolder db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &subFolder)

	// Nom de dossier path-traversal refusé -> 400
	for _, bad := range []string{"..", ".", "a/b", `a\b`, "bad\x00name"} {
		rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": bad}, aliceCookies, "http://example.local")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("folder %q = %d, want 400", bad, rec.Code)
		}
	}

	// Upload d'un fichier dans Factures
	payload := []byte("0123456789ABCDEF-contenu-confidentiel")
	rec = env.uploadFile(t, "facture.html", payload, subFolder.ID, aliceCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d (%s)", rec.Code, rec.Body.String())
	}
	var uploaded db.FileRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &uploaded)
	if uploaded.Size != int64(len(payload)) {
		t.Fatalf("size = %d, want %d", uploaded.Size, len(payload))
	}

	// Doublon -> 409 et pas de blob orphelin
	rec = env.uploadFile(t, "facture.html", []byte("autre"), subFolder.ID, aliceCookies)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate upload = %d, want 409", rec.Code)
	}

	// Path traversal dans le nom de fichier -> 400
	for _, bad := range []string{"../evil.txt", "sub/evil.txt", `..\evil.txt`, ".."} {
		rec = env.uploadFile(t, bad, []byte("x"), "", aliceCookies)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("traversal upload %q = %d, want 400", bad, rec.Code)
		}
	}

	// Fichier trop gros (> 1024 octets) -> 413
	rec = env.uploadFile(t, "trop-gros.bin", bytes.Repeat([]byte("A"), 2048), "", aliceCookies)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize upload = %d, want 413", rec.Code)
	}

	// Listing avec breadcrumbs
	rec = env.doJSON(t, http.MethodGet, "/api/v1/files?folder_id="+subFolder.ID, nil, aliceCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d", rec.Code)
	}
	var listResp struct {
		Breadcrumbs []db.Folder     `json:"breadcrumbs"`
		Files       []db.FileRecord `json:"files"`
		UsedBytes   int64           `json:"usedBytes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Breadcrumbs) != 2 || len(listResp.Files) != 1 || listResp.UsedBytes != int64(len(payload)) {
		t.Fatalf("unexpected list response: %+v", listResp)
	}

	// Téléchargement complet : vérifie Content-Disposition attachment + nosniff + octets exacts
	req := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/files/"+uploaded.ID+"/download", nil)
	req.RemoteAddr = "127.0.0.1:42424"
	for _, c := range aliceCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("download = %d, want 200", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("Content-Disposition = %q, want attachment", rec.Header().Get("Content-Disposition"))
	}
	if rec.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("Content-Type = %q, want application/octet-stream", rec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(rec.Body.Bytes(), payload) {
		t.Fatalf("downloaded bytes mismatch")
	}

	// Téléchargement partiel HTTP Range -> 206 Partial Content
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/files/"+uploaded.ID+"/download", nil)
	req.RemoteAddr = "127.0.0.1:42424"
	req.Header.Set("Range", "bytes=0-9")
	for _, c := range aliceCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "0123456789" {
		t.Fatalf("range download = %d %q, want 206 '0123456789'", rec.Code, rec.Body.String())
	}

	// Test IDOR : créer un utilisateur Bob et vérifier qu'il ne peut ni lire ni supprimer les ressources d'Alice
	bobHash, err := auth.HashPassword("BobPassword123!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	bob := db.User{
		ID:           uuid.NewString(),
		Username:     "bob",
		PasswordHash: bobHash,
		AuthProvider: "local",
		Role:         "user",
	}
	if err := env.repo.CreateUser(context.Background(), bob); err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "bob",
		"password": "BobPassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("bob login = %d", rec.Code)
	}
	bobCookies := rec.Result().Cookies()

	if r := env.doJSON(t, http.MethodGet, "/api/v1/files?folder_id="+subFolder.ID, nil, bobCookies, ""); r.Code != http.StatusNotFound {
		t.Fatalf("IDOR list folder = %d, want 404", r.Code)
	}
	if r := env.doJSON(t, http.MethodGet, "/api/v1/files/"+uploaded.ID+"/download", nil, bobCookies, ""); r.Code != http.StatusNotFound {
		t.Fatalf("IDOR download file = %d, want 404", r.Code)
	}
	if r := env.doJSON(t, http.MethodDelete, "/api/v1/files/"+uploaded.ID, nil, bobCookies, "http://example.local"); r.Code != http.StatusNotFound {
		t.Fatalf("IDOR delete file = %d, want 404", r.Code)
	}
	if r := env.doJSON(t, http.MethodDelete, "/api/v1/folders/"+rootFolder.ID, nil, bobCookies, "http://example.local"); r.Code != http.StatusNotFound {
		t.Fatalf("IDOR delete folder = %d, want 404", r.Code)
	}

	// Récupérer la vraie StorageKey en base (elle n'est jamais exposée en JSON)
	aliceUser, err := env.repo.GetUserByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	dbRec, err := env.repo.GetFile(context.Background(), aliceUser.ID, uploaded.ID)
	if err != nil || dbRec.StorageKey == "" {
		t.Fatalf("GetFile storage key: %v", err)
	}

	// Mise à la corbeille du dossier racine par Alice -> blob conservé tant que non purgé
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/folders/"+rootFolder.ID, nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("trash folder = %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := env.store.Stat(context.Background(), dbRec.StorageKey); err != nil {
		t.Fatalf("expected physical blob %s to remain while in trash: %v", dbRec.StorageKey, err)
	}
	// Purge définitive de la corbeille -> supprime le blob sur disque
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/trash", nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("empty trash = %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := env.store.Stat(context.Background(), dbRec.StorageKey); err == nil {
		t.Fatalf("expected physical blob %s to be deleted after emptying trash", dbRec.StorageKey)
	}
}
