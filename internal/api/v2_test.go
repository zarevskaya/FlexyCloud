package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
)

func setupAliceAndBob(t *testing.T, env *testEnv) (aliceCookies, bobCookies []*http.Cookie) {
	t.Helper()
	rec := env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "alice",
		"password": "AlicePassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup alice = %d", rec.Code)
	}
	aliceCookies = rec.Result().Cookies()

	bobHash, err := auth.HashPassword("BobPassword123!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if err := env.repo.CreateUser(context.Background(), db.User{
		ID:           uuid.NewString(),
		Username:     "bob",
		PasswordHash: bobHash,
		AuthProvider: "local",
		Role:         "user",
	}); err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "bob",
		"password": "BobPassword123!",
	}, nil, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("login bob = %d", rec.Code)
	}
	return aliceCookies, rec.Result().Cookies()
}

func TestV2PreviewSecurityAndRange(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// 1. HTML et SVG doivent être refusés en prévisualisation inline (415)
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"evil.html", []byte("<script>alert(1)</script>")},
		{"icon.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`)},
	} {
		up := env.uploadFile(t, tc.name, tc.data, "", aliceCookies)
		if up.Code != http.StatusCreated {
			t.Fatalf("upload %s = %d", tc.name, up.Code)
		}
		var f db.FileRecord
		_ = json.Unmarshal(up.Body.Bytes(), &f)

		rec := env.doJSON(t, http.MethodGet, "/api/v1/files/"+f.ID+"/preview", nil, aliceCookies, "")
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("preview %s = %d, want 415", tc.name, rec.Code)
		}
	}

	// 2. Fichier texte / code servi en text/plain + CSP stricte + SAMEORIGIN + support Range
	up := env.uploadFile(t, "notes.md", []byte("# Bonjour\nLigne 2"), "", aliceCookies)
	if up.Code != http.StatusCreated {
		t.Fatalf("upload notes.md = %d", up.Code)
	}
	var md db.FileRecord
	_ = json.Unmarshal(up.Body.Bytes(), &md)

	rec := env.doJSON(t, http.MethodGet, "/api/v1/files/"+md.ID+"/preview", nil, aliceCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("preview md = %d, want 200", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("preview md Content-Type = %q, want text/plain", rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q, want SAMEORIGIN", rec.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("unexpected preview CSP: %q", rec.Header().Get("Content-Security-Policy"))
	}

	// 3. Range sur preview (pour audio/vidéo)
	req := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/files/"+md.ID+"/preview", nil)
	req.RemoteAddr = "127.0.0.1:42424"
	req.Header.Set("Range", "bytes=0-8")
	for _, c := range aliceCookies {
		req.AddCookie(c)
	}
	rRec := httptest.NewRecorder()
	env.srv.ServeHTTP(rRec, req)
	if rRec.Code != http.StatusPartialContent || rRec.Body.String() != "# Bonjour" {
		t.Fatalf("range preview = %d %q, want 206 '# Bonjour'", rRec.Code, rRec.Body.String())
	}

	// 4. PDF accepté en application/pdf
	up = env.uploadFile(t, "doc.pdf", []byte("%PDF-1.4\n%test\n"), "", aliceCookies)
	var pdf db.FileRecord
	_ = json.Unmarshal(up.Body.Bytes(), &pdf)
	rec = env.doJSON(t, http.MethodGet, "/api/v1/files/"+pdf.ID+"/preview", nil, aliceCookies, "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("preview pdf = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// 5. IDOR : Bob ne peut pas prévisualiser le fichier d'Alice
	rec = env.doJSON(t, http.MethodGet, "/api/v1/files/"+md.ID+"/preview", nil, bobCookies, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR preview = %d, want 404", rec.Code)
	}
}

func TestV2RenameMoveAndCyclePrevention(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// Créer A -> B et un fichier dans A
	rec := env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "A"}, aliceCookies, "http://example.local")
	var fA db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &fA)

	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "B", "parentId": fA.ID}, aliceCookies, "http://example.local")
	var fB db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &fB)

	up := env.uploadFile(t, "doc.txt", []byte("hello"), fA.ID, aliceCookies)
	var file db.FileRecord
	_ = json.Unmarshal(up.Body.Bytes(), &file)

	// Renommer + déplacer le fichier vers B
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/files/"+file.ID, map[string]any{
		"name":     "doc-renomme.txt",
		"folderId": fB.ID,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("patch file = %d (%s)", rec.Code, rec.Body.String())
	}
	var updatedFile db.FileRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &updatedFile)
	if updatedFile.Name != "doc-renomme.txt" || updatedFile.FolderID == nil || *updatedFile.FolderID != fB.ID {
		t.Fatalf("unexpected updated file: %+v", updatedFile)
	}

	// Remettre le fichier à la racine (folderId: null)
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/files/"+file.ID, map[string]any{
		"folderId": nil,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("move file to root = %d (%s)", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &updatedFile)
	if updatedFile.FolderID != nil {
		t.Fatalf("expected nil folderId, got %v", *updatedFile.FolderID)
	}

	// Anti-cycle : déplacer A dans A ou dans son enfant B -> 400
	for _, target := range []string{fA.ID, fB.ID} {
		rec = env.doJSON(t, http.MethodPatch, "/api/v1/folders/"+fA.ID, map[string]any{
			"parentId": target,
		}, aliceCookies, "http://example.local")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("cycle move A->%s = %d, want 400", target, rec.Code)
		}
	}

	// Renommer B et le remonter à la racine
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/folders/"+fB.ID, map[string]any{
		"name":     "B-racine",
		"parentId": nil,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("patch folder = %d (%s)", rec.Code, rec.Body.String())
	}

	// IDOR : Bob ne peut pas modifier le fichier ni le dossier d'Alice
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/files/"+file.ID, map[string]any{"name": "hack.txt"}, bobCookies, "http://example.local")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR patch file = %d, want 404", rec.Code)
	}
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/folders/"+fA.ID, map[string]any{"name": "hack"}, bobCookies, "http://example.local")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR patch folder = %d, want 404", rec.Code)
	}
}

func TestV2TrashRestoreAndPurge(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	rec := env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Projets"}, aliceCookies, "http://example.local")
	var folder db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &folder)

	up := env.uploadFile(t, "plan.txt", []byte("secret-plan"), folder.ID, aliceCookies)
	var file db.FileRecord
	_ = json.Unmarshal(up.Body.Bytes(), &file)
	aliceUser, _ := env.repo.GetUserByUsername(context.Background(), "alice")
	dbFile, err := env.repo.GetFile(context.Background(), aliceUser.ID, file.ID)
	if err != nil || dbFile.StorageKey == "" {
		t.Fatalf("GetFile storage key: %v", err)
	}

	// Mettre le dossier à la corbeille
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/folders/"+folder.ID, nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("trash folder = %d", rec.Code)
	}

	// La corbeille doit afficher 1 dossier (et pas le fichier enfant en doublon au niveau racine)
	rec = env.doJSON(t, http.MethodGet, "/api/v1/trash", nil, aliceCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list trash = %d", rec.Code)
	}
	var trash db.TrashList
	_ = json.Unmarshal(rec.Body.Bytes(), &trash)
	if len(trash.Folders) != 1 || len(trash.Files) != 0 || trash.TotalBytes != int64(len("secret-plan")) {
		t.Fatalf("unexpected trash list: %+v", trash)
	}

	// Créer un nouveau dossier du même nom "Projets" avant de restaurer -> collision gérée automatiquement
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Projets"}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("recreate Projets = %d", rec.Code)
	}

	// IDOR : Bob ne peut pas restaurer ni purger la corbeille d'Alice
	rec = env.doJSON(t, http.MethodPost, "/api/v1/trash/restore", map[string]string{
		"kind": "folder",
		"id":   folder.ID,
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR restore = %d, want 404", rec.Code)
	}

	// Alice restaure son dossier -> renommé automatiquement en "Projets (restauré)" avec son fichier intact
	rec = env.doJSON(t, http.MethodPost, "/api/v1/trash/restore", map[string]string{
		"kind": "folder",
		"id":   folder.ID,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("restore folder = %d (%s)", rec.Code, rec.Body.String())
	}
	var restResp struct {
		Folder db.Folder `json:"folder"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &restResp)
	if restResp.Folder.Name != "Projets (restauré)" {
		t.Fatalf("restored folder name = %q, want 'Projets (restauré)'", restResp.Folder.Name)
	}

	// Vérifier que le fichier à l'intérieur est de nouveau accessible
	rec = env.doJSON(t, http.MethodGet, "/api/v1/files/"+file.ID+"/download", nil, aliceCookies, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "secret-plan" {
		t.Fatalf("download restored file = %d %q", rec.Code, rec.Body.String())
	}

	// Remettre à la corbeille puis purger individuellement -> blob supprimé du disque
	env.doJSON(t, http.MethodDelete, "/api/v1/folders/"+folder.ID, nil, aliceCookies, "http://example.local")
	if _, err := env.store.Stat(context.Background(), dbFile.StorageKey); err != nil {
		t.Fatalf("expected blob %s to exist before purge: %v", dbFile.StorageKey, err)
	}
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/trash/folder/"+folder.ID, nil, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("purge folder = %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := env.store.Stat(context.Background(), dbFile.StorageKey); err == nil {
		t.Fatalf("expected blob %s to be deleted after purge", dbFile.StorageKey)
	}
}

func TestV2StreamingZipAndGlobalSearch(t *testing.T) {
	env := newTestEnv(t, 1<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// Arborescence : Archives / 2026 / facture-janvier.txt + Archives / supprime.txt (mis à la corbeille)
	rec := env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Archives"}, aliceCookies, "http://example.local")
	var fRoot db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &fRoot)

	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "2026", "parentId": fRoot.ID}, aliceCookies, "http://example.local")
	var fSub db.Folder
	_ = json.Unmarshal(rec.Body.Bytes(), &fSub)

	env.uploadFile(t, "facture-janvier.txt", []byte("montant: 42 EUR"), fSub.ID, aliceCookies)
	upDel := env.uploadFile(t, "supprime.txt", []byte("ne doit pas apparaitre"), fRoot.ID, aliceCookies)
	var delFile db.FileRecord
	_ = json.Unmarshal(upDel.Body.Bytes(), &delFile)
	env.doJSON(t, http.MethodDelete, "/api/v1/files/"+delFile.ID, nil, aliceCookies, "http://example.local")

	// 1. Export ZIP en streaming du dossier Archives
	rec = env.doJSON(t, http.MethodGet, "/api/v1/folders/"+fRoot.ID+"/archive", nil, aliceCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("archive = %d (%s)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("archive Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	foundFacture := false
	for _, zf := range zr.File {
		if zf.Name == "supprime.txt" {
			t.Fatalf("trashed file leaked into ZIP archive")
		}
		if zf.Name == "2026/facture-janvier.txt" {
			rc, err := zf.Open()
			if err != nil {
				t.Fatalf("open zip entry: %v", err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			if string(b) != "montant: 42 EUR" {
				t.Fatalf("zip content = %q", string(b))
			}
			foundFacture = true
		}
	}
	if !foundFacture {
		t.Fatalf("expected 2026/facture-janvier.txt in ZIP")
	}

	// IDOR sur archive ZIP
	rec = env.doJSON(t, http.MethodGet, "/api/v1/folders/"+fRoot.ID+"/archive", nil, bobCookies, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR archive = %d, want 404", rec.Code)
	}

	// 2. Recherche globale
	rec = env.doJSON(t, http.MethodGet, "/api/v1/search?q=facture", nil, aliceCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("search = %d", rec.Code)
	}
	var searchResp struct {
		Files       []db.FileRecord   `json:"files"`
		FolderPaths map[string]string `json:"folderPaths"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &searchResp)
	if len(searchResp.Files) != 1 || searchResp.Files[0].Name != "facture-janvier.txt" {
		t.Fatalf("unexpected search files: %+v", searchResp.Files)
	}
	if searchResp.FolderPaths[fSub.ID] != "Archives / 2026" {
		t.Fatalf("folderPath = %q, want 'Archives / 2026'", searchResp.FolderPaths[fSub.ID])
	}

	// La recherche ne retourne pas les fichiers à la corbeille ni ceux d'un autre utilisateur
	rec = env.doJSON(t, http.MethodGet, "/api/v1/search?q=supprime", nil, aliceCookies, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &searchResp)
	if len(searchResp.Files) != 0 {
		t.Fatalf("trashed file appeared in search: %+v", searchResp.Files)
	}
	rec = env.doJSON(t, http.MethodGet, "/api/v1/search?q=facture", nil, bobCookies, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &searchResp)
	if len(searchResp.Files) != 0 {
		t.Fatalf("IDOR search leaked Alice's files to Bob")
	}
}
