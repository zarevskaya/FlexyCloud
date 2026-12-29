package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"cloud/internal/db"
)

func TestTextEditorCreateUpdateAndSecurity(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// 1. Création directe d'une note Markdown (sans extension -> .md ajouté auto)
	rec := env.doJSON(t, http.MethodPost, "/api/v1/files/text", map[string]any{
		"folderId": nil,
		"name":     "Courses",
		"content":  "# Liste\n- [ ] Pain\n- [x] Lait\n",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create text file = %d (%s)", rec.Code, rec.Body.String())
	}
	var created db.FileRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Name != "Courses.md" || created.MimeType != "text/markdown" {
		t.Fatalf("unexpected created text file: %+v", created)
	}

	alice, _ := env.repo.GetUserByUsername(context.Background(), "alice")
	dbBefore, _ := env.repo.GetFile(context.Background(), alice.ID, created.ID)

	// Doublon -> 409
	rec = env.doJSON(t, http.MethodPost, "/api/v1/files/text", map[string]any{
		"name":    "Courses.md",
		"content": "autre",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate text file = %d, want 409", rec.Code)
	}

	// Path traversal refusé -> 400
	rec = env.doJSON(t, http.MethodPost, "/api/v1/files/text", map[string]any{
		"name":    "../evil.txt",
		"content": "nope",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal text file = %d, want 400", rec.Code)
	}

	// 2. Mise à jour atomique du contenu : nouveau blob, ancien blob supprimé du disque
	newText := "# Liste mise à jour\n- [x] Pain\n- [x] Lait\n"
	rec = env.doJSON(t, http.MethodPut, "/api/v1/files/"+created.ID+"/content", map[string]string{
		"content": newText,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("update content = %d (%s)", rec.Code, rec.Body.String())
	}
	var updated db.FileRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if updated.Size != int64(len(newText)) || updated.SHA256 == created.SHA256 {
		t.Fatalf("expected updated size & sha256: %+v", updated)
	}

	// L'ancien blob est désormais conservé dans l'historique des versions (et le téléchargement renvoie le nouveau texte)
	if _, err := env.store.Stat(context.Background(), dbBefore.StorageKey); err != nil {
		t.Fatalf("old blob %s should be archived in file_versions: %v", dbBefore.StorageKey, err)
	}
	verRec := env.doJSON(t, http.MethodGet, "/api/v1/files/"+created.ID+"/versions", nil, aliceCookies, "")
	if verRec.Code != http.StatusOK {
		t.Fatalf("list versions = %d (%s)", verRec.Code, verRec.Body.String())
	}
	dl := env.doJSON(t, http.MethodGet, "/api/v1/files/"+created.ID+"/download", nil, aliceCookies, "")
	if dl.Code != http.StatusOK || dl.Body.String() != newText {
		t.Fatalf("downloaded updated text = %d %q", dl.Code, dl.Body.String())
	}

	// 3. IDOR : Bob ne peut pas modifier la note d'Alice -> 404
	rec = env.doJSON(t, http.MethodPut, "/api/v1/files/"+created.ID+"/content", map[string]string{
		"content": "hacked",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR update content = %d, want 404", rec.Code)
	}

	// 4. Un fichier binaire (PNG) ne peut pas être édité en texte -> 415
	upPng := env.uploadFile(t, "pic.png", makeTestPNG(t, 64, 64), "", aliceCookies)
	var pic db.FileRecord
	_ = json.Unmarshal(upPng.Body.Bytes(), &pic)
	rec = env.doJSON(t, http.MethodPut, "/api/v1/files/"+pic.ID+"/content", map[string]string{
		"content": "not-an-image",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("edit binary file = %d, want 415", rec.Code)
	}
}
