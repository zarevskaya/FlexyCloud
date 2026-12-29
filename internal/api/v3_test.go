package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"cloud/internal/db"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 160, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestV3ThumbnailsEnsurePathAndBatchActions(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// 1. Miniatures JPEG + ETag 304 + refus non-image (415) + anti-IDOR (404)
	pngBytes := makeTestPNG(t, 600, 300)
	upImg := env.uploadFile(t, "photo.png", pngBytes, "", aliceCookies)
	if upImg.Code != http.StatusCreated {
		t.Fatalf("upload photo.png = %d (%s)", upImg.Code, upImg.Body.String())
	}
	var photo db.FileRecord
	_ = json.Unmarshal(upImg.Body.Bytes(), &photo)

	rec := env.doJSON(t, http.MethodGet, "/api/v1/files/"+photo.ID+"/thumb", nil, aliceCookies, "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("thumb = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || cfg.Width != 400 || cfg.Height != 200 {
		t.Fatalf("unexpected thumb jpeg dims: %dx%d err=%v", cfg.Width, cfg.Height, err)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected ETag on thumb")
	}

	// Requête conditionnelle If-None-Match -> 304 Not Modified
	req := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/files/"+photo.ID+"/thumb", nil)
	req.RemoteAddr = "127.0.0.1:42424"
	req.Header.Set("If-None-Match", etag)
	for _, c := range aliceCookies {
		req.AddCookie(c)
	}
	rec304 := httptest.NewRecorder()
	env.srv.ServeHTTP(rec304, req)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("thumb 304 = %d, want 304", rec304.Code)
	}

	// IDOR miniature -> 404
	rec = env.doJSON(t, http.MethodGet, "/api/v1/files/"+photo.ID+"/thumb", nil, bobCookies, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("IDOR thumb = %d, want 404", rec.Code)
	}

	// Fichier texte -> 415 sur /thumb
	upTxt := env.uploadFile(t, "readme.txt", []byte("bonjour"), "", aliceCookies)
	var txt db.FileRecord
	_ = json.Unmarshal(upTxt.Body.Bytes(), &txt)
	rec = env.doJSON(t, http.MethodGet, "/api/v1/files/"+txt.ID+"/thumb", nil, aliceCookies, "")
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("non-image thumb = %d, want 415", rec.Code)
	}

	// 2. EnsureFolderPath idempotent + rejet path-traversal
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders/ensure-path", map[string]any{
		"parentId": nil,
		"segments": []string{"Vacances", "2026", "Corse"},
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("ensure-path #1 = %d (%s)", rec.Code, rec.Body.String())
	}
	var ep1 struct {
		Folder db.Folder `json:"folder"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ep1)

	// Second appel identique : doit renvoyer exactement le même dossier (idempotent)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders/ensure-path", map[string]any{
		"parentId": nil,
		"segments": []string{"Vacances", "2026", "Corse"},
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("ensure-path #2 = %d", rec.Code)
	}
	var ep2 struct {
		Folder db.Folder `json:"folder"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ep2)
	if ep1.Folder.ID != ep2.Folder.ID {
		t.Fatalf("ensure-path not idempotent: %s != %s", ep1.Folder.ID, ep2.Folder.ID)
	}

	// Path traversal refusé -> 400
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders/ensure-path", map[string]any{
		"parentId": nil,
		"segments": []string{"Vacances", "..", "etc"},
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ensure-path traversal = %d, want 400", rec.Code)
	}

	// 3. Actions groupées : ZIP multi-sélection + Move groupé + Trash groupé
	env.uploadFile(t, "plage.txt", []byte("sable"), ep1.Folder.ID, aliceCookies)

	rec = env.doJSON(t, http.MethodPost, "/api/v1/batch/archive", map[string]any{
		"fileIds":   []string{txt.ID},
		"folderIds": []string{ep1.Folder.ID},
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("batch archive = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("batch zip invalid: %v", err)
	}
	names := map[string]bool{}
	for _, zf := range zr.File {
		names[zf.Name] = true
	}
	if !names["readme.txt"] || !names["Corse/plage.txt"] {
		t.Fatalf("missing expected entries in batch zip: %+v", names)
	}

	// Batch move : déplacer photo + txt dans Corse
	rec = env.doJSON(t, http.MethodPost, "/api/v1/batch/move", map[string]any{
		"fileIds":        []string{photo.ID, txt.ID},
		"folderIds":      []string{},
		"targetFolderId": ep1.Folder.ID,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("batch move = %d (%s)", rec.Code, rec.Body.String())
	}
	var moveRes struct {
		MovedFiles int `json:"movedFiles"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &moveRes)
	if moveRes.MovedFiles != 2 {
		t.Fatalf("movedFiles = %d, want 2", moveRes.MovedFiles)
	}

	// Batch trash : Bob ne peut pas supprimer les fichiers d'Alice
	rec = env.doJSON(t, http.MethodPost, "/api/v1/batch/trash", map[string]any{
		"fileIds":   []string{photo.ID},
		"folderIds": []string{},
	}, bobCookies, "http://example.local")
	var bobTrash struct {
		TrashedFiles int `json:"trashedFiles"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobTrash)
	if bobTrash.TrashedFiles != 0 {
		t.Fatalf("IDOR batch trash trashed %d files!", bobTrash.TrashedFiles)
	}

	// Alice met à la corbeille photo + txt en une requête
	rec = env.doJSON(t, http.MethodPost, "/api/v1/batch/trash", map[string]any{
		"fileIds":   []string{photo.ID, txt.ID},
		"folderIds": []string{},
	}, aliceCookies, "http://example.local")
	var aliceTrash struct {
		TrashedFiles int `json:"trashedFiles"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &aliceTrash)
	if aliceTrash.TrashedFiles != 2 {
		t.Fatalf("alice batch trash = %d, want 2", aliceTrash.TrashedFiles)
	}
}
