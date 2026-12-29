package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestDashboardStatsServicesAndIsolation(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)
	origin := "http://example.local"

	// Alice crée un dossier + une note Markdown + un partage + active WebDAV serveur
	rec := env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Notes"}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder: %d", rec.Code)
	}
	var fld struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &fld)

	rec = env.doJSON(t, http.MethodPost, "/api/v1/files/text", map[string]any{
		"folderId": fld.ID,
		"name":     "readme.md",
		"content":  "# Mon Cloud\nTableau de bord",
	}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create text file: %d %s", rec.Code, rec.Body.String())
	}
	var note struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &note)

	// Met le dossier en favori
	rec = env.doJSON(t, http.MethodPut, "/api/v1/folders/"+fld.ID+"/star", map[string]bool{"starred": true}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("star folder: %d", rec.Code)
	}

	// Crée un partage public sur la note
	rec = env.doJSON(t, http.MethodPost, "/api/v1/shares", map[string]any{"kind": "file", "id": note.ID}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create share: %d", rec.Code)
	}

	// Active WebDAV serveur et S3 global
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/webdav", map[string]bool{"enabled": true}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable webdav: %d", rec.Code)
	}
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/s3", map[string]bool{"enabled": true}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable s3: %d", rec.Code)
	}

	// 1. Dashboard d'Alice (admin)
	rec = env.doJSON(t, http.MethodGet, "/api/v1/dashboard", nil, aliceCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("dashboard alice: %d %s", rec.Code, rec.Body.String())
	}
	var aliceDash struct {
		Storage struct {
			ActiveBytes    int64 `json:"activeBytes"`
			DiskTotalBytes int64 `json:"diskTotalBytes"`
			DiskFreeBytes  int64 `json:"diskFreeBytes"`
		} `json:"storage"`
		Counts struct {
			Files           int `json:"files"`
			Folders         int `json:"folders"`
			Favorites       int `json:"favorites"`
			Shares          int `json:"shares"`
			RecentUploads7d int `json:"recentUploads7d"`
		} `json:"counts"`
		Categories []struct {
			ID    string `json:"id"`
			Count int    `json:"count"`
		} `json:"categories"`
		Services struct {
			WebDAVServer struct {
				Enabled bool `json:"enabled"`
			} `json:"webdavServer"`
			S3 struct {
				Enabled bool `json:"enabled"`
			} `json:"s3"`
			SFTP struct {
				Enabled bool `json:"enabled"`
			} `json:"sftp"`
			WebDAVMounts struct {
				Enabled bool `json:"enabled"`
			} `json:"webdavMounts"`
		} `json:"services"`
		Admin *struct {
			TotalUsers   int `json:"totalUsers"`
			TotalFiles   int `json:"totalFiles"`
			TotalFolders int `json:"totalFolders"`
		} `json:"admin"`
		RecentFiles []struct {
			Name string `json:"name"`
		} `json:"recentFiles"`
		FolderPaths map[string]string `json:"folderPaths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &aliceDash); err != nil {
		t.Fatalf("decode alice dashboard: %v", err)
	}

	if aliceDash.Counts.Files != 1 || aliceDash.Counts.Folders != 1 || aliceDash.Counts.Favorites != 1 || aliceDash.Counts.Shares != 1 {
		t.Fatalf("compteurs alice inattendus: %+v", aliceDash.Counts)
	}
	if aliceDash.Counts.RecentUploads7d != 1 || aliceDash.Storage.ActiveBytes == 0 || aliceDash.Storage.DiskTotalBytes <= 0 {
		t.Fatalf("stockage/recents inattendus: storage=%+v counts=%+v", aliceDash.Storage, aliceDash.Counts)
	}
	if !aliceDash.Services.WebDAVServer.Enabled || !aliceDash.Services.S3.Enabled || aliceDash.Services.SFTP.Enabled || aliceDash.Services.WebDAVMounts.Enabled {
		t.Fatalf("statuts services inattendus: %+v", aliceDash.Services)
	}
	if aliceDash.Admin == nil || aliceDash.Admin.TotalUsers != 2 || aliceDash.Admin.TotalFiles != 1 {
		t.Fatalf("stats admin inattendues: %+v", aliceDash.Admin)
	}
	if len(aliceDash.RecentFiles) != 1 || aliceDash.RecentFiles[0].Name != "readme.md" || aliceDash.FolderPaths[fld.ID] != "Notes" {
		t.Fatalf("recentFiles/folderPaths inattendus: files=%+v paths=%+v", aliceDash.RecentFiles, aliceDash.FolderPaths)
	}
	foundCode := false
	for _, c := range aliceDash.Categories {
		if c.ID == "code" && c.Count == 1 {
			foundCode = true
		}
	}
	if !foundCode {
		t.Fatalf("readme.md devrait être classé en 'code': %+v", aliceDash.Categories)
	}

	// 2. Dashboard de Bob (utilisateur non-admin) -> isolé et sans bloc admin
	rec = env.doJSON(t, http.MethodGet, "/api/v1/dashboard", nil, bobCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("dashboard bob: %d", rec.Code)
	}
	var bobDash struct {
		Counts struct {
			Files   int `json:"files"`
			Folders int `json:"folders"`
		} `json:"counts"`
		Admin any `json:"admin"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobDash)
	if bobDash.Counts.Files != 0 || bobDash.Counts.Folders != 0 {
		t.Fatalf("bob ne doit pas voir les fichiers d'alice: %+v", bobDash.Counts)
	}
	if bobDash.Admin != nil {
		t.Fatal("le bloc admin ne doit pas être exposé à un utilisateur non-admin")
	}

	// 3. Préférence startTab = "dashboard" et configuration granulaire des widgets
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
		"startTab": "dashboard",
		"dashboard": map[string]any{
			"kpiTrash":            false,
			"recentActivity":      false,
			"recentFilesLimit":    10,
			"recentActivityLimit": 99,
		},
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("update dashboard prefs: %d %s", rec.Code, rec.Body.String())
	}
	var prefs struct {
		StartTab  string `json:"startTab"`
		Dashboard struct {
			QuickActions        bool `json:"quickActions"`
			KPIFiles            bool `json:"kpiFiles"`
			KPITrash            bool `json:"kpiTrash"`
			Storage             bool `json:"storage"`
			RecentFilesLimit    int  `json:"recentFilesLimit"`
			RecentActivity      bool `json:"recentActivity"`
			RecentActivityLimit int  `json:"recentActivityLimit"`
		} `json:"dashboard"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prefs)
	if prefs.StartTab != "dashboard" {
		t.Fatalf("attendait startTab=dashboard, reçu %q", prefs.StartTab)
	}
	if !prefs.Dashboard.QuickActions || !prefs.Dashboard.KPIFiles || !prefs.Dashboard.Storage {
		t.Fatalf("les widgets non modifiés doivent rester actifs: %+v", prefs.Dashboard)
	}
	if prefs.Dashboard.KPITrash || prefs.Dashboard.RecentActivity {
		t.Fatalf("les widgets désactivés doivent être à false: %+v", prefs.Dashboard)
	}
	if prefs.Dashboard.RecentFilesLimit != 10 || prefs.Dashboard.RecentActivityLimit != 20 {
		t.Fatalf("bornage limites inattendu: %+v", prefs.Dashboard)
	}

	// 4. Modifier un autre champ (theme) ne doit pas écraser les réglages dashboard
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{"theme": "midnight"}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("update theme: %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prefs)
	if prefs.Dashboard.KPITrash || prefs.Dashboard.RecentFilesLimit != 10 {
		t.Fatalf("les préférences dashboard ont été perdues après mise à jour thème: %+v", prefs.Dashboard)
	}
}
