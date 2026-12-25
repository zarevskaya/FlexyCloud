package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"cloud/internal/db"
)

func sanitizeAuditText(s string, maxLen int) string {
	var b strings.Builder
	b.Grow(min(len(s), maxLen))
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) {
			continue
		}
		if b.Len() >= maxLen {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s *Server) audit(r *http.Request, userID *string, username, action, target string, ok bool) {
	ip := ""
	if r != nil {
		ip = s.clientIP(r)
	}
	entry := db.AuditEntry{
		UserID:   userID,
		Username: sanitizeAuditText(username, 64),
		Action:   sanitizeAuditText(action, 48),
		Target:   sanitizeAuditText(target, 180),
		IP:       sanitizeAuditText(ip, 64),
		OK:       ok,
	}
	if err := s.repo.RecordAudit(context.Background(), entry); err != nil && s.log != nil {
		s.log.Warn("enregistrement audit échoué", "action", action, "error", err)
	}
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 200 {
			limit = v
		}
	}

	var entries []db.AuditEntry
	var err error
	scope := "self"
	if u.Role == "admin" && r.URL.Query().Get("scope") == "all" {
		scope = "all"
		entries, err = s.repo.ListAllAudit(r.Context(), limit)
	} else {
		entries, err = s.repo.ListUserAudit(r.Context(), u.ID, limit)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture du journal impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scope":              scope,
		"entries":            entries,
		"trashRetentionDays": s.defaultTrashRetentionDays(r.Context()),
	})
}

// RunMaintenance purge automatiquement la corbeille expirée selon les préférences de chaque utilisateur
// (ou TRASH_RETENTION_DAYS par défaut) et élague les anciens logs d'audit (> 90 jours).
func (s *Server) RunMaintenance(ctx context.Context) (purgedBlobs int) {
	now := time.Now()
	defaultDays := s.defaultTrashRetentionDays(ctx)

	if users, err := s.repo.ListUsersAdmin(ctx); err == nil && len(users) > 0 {
		for _, uSummary := range users {
			u, err := s.repo.GetUserByID(ctx, uSummary.ID)
			if err != nil {
				continue
			}
			prefs := parseUserPreferences(u)
			if !prefs.TrashAutoEmpty {
				continue
			}
			days := prefs.TrashRetentionDays
			if days <= 0 {
				days = defaultDays
			}
			if days <= 0 {
				continue
			}
			cutoff := now.Add(-time.Duration(days) * 24 * time.Hour).Unix()
			keys, err := s.repo.PurgeExpiredTrashForUser(ctx, u.ID, cutoff)
			if err != nil {
				if s.log != nil {
					s.log.Warn("purge auto corbeille échouée", "user", u.Username, "error", err)
				}
				continue
			}
			if len(keys) > 0 {
				for _, k := range keys {
					if err := s.store.Delete(ctx, k); err != nil && s.log != nil {
						s.log.Warn("suppression blob purge auto échouée", "key", k, "error", err)
					}
					if s.thumbs != nil {
						s.thumbs.Delete(k)
					}
				}
				purgedBlobs += len(keys)
			}
		}
		if purgedBlobs > 0 {
			if s.log != nil {
				s.log.Info("purge auto corbeille effectuée", "blobs", purgedBlobs)
			}
			_ = s.repo.RecordAudit(ctx, db.AuditEntry{
				Username: "système",
				Action:   "trash.auto_purge",
				Target:   strconv.Itoa(purgedBlobs) + " fichier(s) expiré(s)",
				OK:       true,
			})
		}
	}

	auditCutoff := now.Add(-90 * 24 * time.Hour).Unix()
	if err := s.repo.PruneOldAuditLogs(ctx, auditCutoff); err != nil && s.log != nil {
		s.log.Warn("élagage journal audit échoué", "error", err)
	}
	s.RunScheduledAntivirusScan(ctx)
	s.runAutoDBBackupIfDue(ctx, now)
	s.cleanupStaleChunkUploads(ctx, now)
	return purgedBlobs
}

// runAutoDBBackupIfDue crée une sauvegarde SQLite quotidienne dans <DataDir>/backups/
// (une fois par jour UTC) et ne conserve que les 7 plus récentes.
func (s *Server) runAutoDBBackupIfDue(ctx context.Context, now time.Time) {
	if strings.TrimSpace(s.cfg.DataDir) == "" {
		return
	}
	backupDir := filepath.Join(s.cfg.DataDir, "backups")
	targetName := "flexycloud-auto-" + now.UTC().Format("2006-01-02") + ".db"
	targetPath := filepath.Join(backupDir, targetName)
	if _, err := os.Stat(targetPath); err == nil {
		return
	}
	if err := os.MkdirAll(backupDir, 0o750); err != nil {
		if s.log != nil {
			s.log.Warn("création dossier sauvegardes auto échouée", "dir", backupDir, "error", err)
		}
		return
	}
	tmpPath := targetPath + ".tmp"
	_ = os.Remove(tmpPath)
	if err := s.repo.BackupTo(ctx, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		if s.log != nil {
			s.log.Warn("sauvegarde auto SQLite échouée", "error", err)
		}
		return
	}
	_ = os.Chmod(tmpPath, 0o600)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		if s.log != nil {
			s.log.Warn("finalisation sauvegarde auto SQLite échouée", "error", err)
		}
		return
	}
	if s.log != nil {
		s.log.Info("sauvegarde auto SQLite créée", "path", targetPath)
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		return
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "flexycloud-auto-") && strings.HasSuffix(e.Name(), ".db") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	for len(files) > 7 {
		_ = os.Remove(filepath.Join(backupDir, files[0]))
		files = files[1:]
	}
}
