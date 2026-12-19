package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

func (s *Server) handleAdminBackupDB(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)

	tmpDir := os.TempDir()
	if s.cfg.DataDir != "" {
		cacheDir := filepath.Join(s.cfg.DataDir, "cache")
		if err := os.MkdirAll(cacheDir, 0o700); err == nil {
			tmpDir = cacheDir
		}
	}
	tmpPath := filepath.Join(tmpDir, "cloud-backup-"+uuid.NewString()+".db")
	defer func() { _ = os.Remove(tmpPath) }()

	if err := s.repo.BackupTo(r.Context(), tmpPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création de la sauvegarde SQLite impossible"})
		return
	}
	_ = os.Chmod(tmpPath, 0o600)

	f, err := os.Open(tmpPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de la sauvegarde impossible"})
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "stat sauvegarde impossible"})
		return
	}

	filename := fmt.Sprintf("cloud-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.backup.db", filename, true)

	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}
