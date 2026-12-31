package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"cloud/internal/api"
)

func TestStorageAnalyzerLargestAndDuplicates(t *testing.T) {
	env := newTestEnv(t, 5<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// Alice crée un dossier et y dépose des fichiers (dont 2 doublons + 1 gros fichier)
	rec := env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Archives"}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder = %d (%s)", rec.Code, rec.Body.String())
	}
	var folder struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &folder)

	dupBody := []byte(strings.Repeat("duplicate-content-", 120))
	bigBody := []byte(strings.Repeat("big-file-payload-", 400))

	if r := env.uploadFile(t, "dup-a.txt", dupBody, "", aliceCookies); r.Code != http.StatusCreated {
		t.Fatalf("upload dup-a = %d", r.Code)
	}
	if r := env.uploadFile(t, "dup-b.txt", dupBody, folder.ID, aliceCookies); r.Code != http.StatusCreated {
		t.Fatalf("upload dup-b = %d", r.Code)
	}
	if r := env.uploadFile(t, "big.bin", bigBody, folder.ID, aliceCookies); r.Code != http.StatusCreated {
		t.Fatalf("upload big = %d", r.Code)
	}
	// Bob upload le même contenu : ne doit jamais fuiter dans l'analyse d'Alice
	if r := env.uploadFile(t, "bob-dup.txt", dupBody, "", bobCookies); r.Code != http.StatusCreated {
		t.Fatalf("upload bob = %d", r.Code)
	}

	// Non authentifié -> 401
	if r := env.doJSON(t, http.MethodGet, "/api/v1/storage/analyze", nil, nil, ""); r.Code != http.StatusUnauthorized {
		t.Fatalf("unauth analyze = %d, want 401", r.Code)
	}

	// Analyse d'Alice
	res := env.doJSON(t, http.MethodGet, "/api/v1/storage/analyze", nil, aliceCookies, "")
	if res.Code != http.StatusOK {
		t.Fatalf("alice analyze = %d (%s)", res.Code, res.Body.String())
	}
	var out api.StorageAnalysisResponse
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.TotalFiles != 3 {
		t.Fatalf("TotalFiles = %d, want 3", out.TotalFiles)
	}
	if out.DuplicateGroupsCount != 1 || out.DuplicateFilesCount != 1 {
		t.Fatalf("duplicates = %d groups / %d files, want 1 / 1", out.DuplicateGroupsCount, out.DuplicateFilesCount)
	}
	if out.TotalReclaimableBytes != int64(len(dupBody)) {
		t.Fatalf("reclaimable = %d, want %d", out.TotalReclaimableBytes, len(dupBody))
	}
	if len(out.LargestFiles) != 3 || out.LargestFiles[0].Name != "big.bin" || out.LargestFiles[0].FolderPath != "Archives" {
		t.Fatalf("unexpected largestFiles[0]: %+v", out.LargestFiles)
	}
	if len(out.DuplicateGroups) != 1 || len(out.DuplicateGroups[0].Files) != 2 {
		t.Fatalf("unexpected duplicate groups: %+v", out.DuplicateGroups)
	}
}
