package api

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cloud/internal/db"
)

type dashboardModuleStatus struct {
	Enabled    bool `json:"enabled"`
	Total      int  `json:"total"`
	Active     int  `json:"active"`
	Accessible int  `json:"accessible"`
}

type dashboardAdminSummary struct {
	TotalUsers        int   `json:"totalUsers"`
	TotalFiles        int   `json:"totalFiles"`
	TotalFolders      int   `json:"totalFolders"`
	TotalStorageBytes int64 `json:"totalStorageBytes"`
	TotalShares       int   `json:"totalShares"`
	UptimeSeconds     int64 `json:"uptimeSeconds"`
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := currentUser(r)
	isAdmin := u.Role == "admin"
	now := time.Now().Unix()
	dashPrefs := parseUserPreferences(u).Dashboard

	stats, err := s.repo.GetUserDashboardStats(ctx, u.ID, now)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des statistiques impossible"})
		return
	}

	recentFiles, err := s.repo.ListRecentFiles(ctx, u.ID, dashPrefs.RecentFilesLimit)
	if err != nil {
		recentFiles = []db.FileRecord{}
	}

	// Chemins lisibles des dossiers parents pour les fichiers récents
	folderPaths := map[string]string{}
	if len(recentFiles) > 0 {
		if allFolders, ferr := s.repo.ListAllFolders(ctx, u.ID); ferr == nil {
			byID := make(map[string]db.Folder, len(allFolders))
			for _, f := range allFolders {
				byID[f.ID] = f
			}
			for _, rf := range recentFiles {
				if rf.FolderID == nil || *rf.FolderID == "" {
					continue
				}
				if _, ok := folderPaths[*rf.FolderID]; ok {
					continue
				}
				var parts []string
				cur := *rf.FolderID
				for depth := 0; depth < 32 && cur != ""; depth++ {
					fld, ok := byID[cur]
					if !ok {
						break
					}
					parts = append(parts, fld.Name)
					if fld.ParentID == nil {
						break
					}
					cur = *fld.ParentID
				}
				for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
					parts[i], parts[j] = parts[j], parts[i]
				}
				if len(parts) > 0 {
					joined := ""
					for i, p := range parts {
						if i > 0 {
							joined += " / "
						}
						joined += p
					}
					folderPaths[*rf.FolderID] = joined
				}
			}
		}
	}

	// Statut des services opt-in
	settings, _ := s.repo.GetAppSettings(ctx)
	webdavServerEnabled := settings[settingWebDAVEnabled] == "1"
	s3Enabled := settings[settingS3Enabled] == "1"
	sftpEnabled := settings[settingSFTPEnabled] == "1"
	webdavMountsEnabled := settings[settingWebDAVMountsEnabled] == "1"

	s3Status := dashboardModuleStatus{Enabled: s3Enabled}
	sftpStatus := dashboardModuleStatus{Enabled: sftpEnabled}
	webdavExtStatus := dashboardModuleStatus{Enabled: webdavMountsEnabled}

	if isAdmin {
		if all, err := s.repo.ListAllS3Mounts(ctx); err == nil {
			s3Status.Total = len(all)
			for _, m := range all {
				if m.Enabled {
					s3Status.Active++
				}
			}
		}
		if all, err := s.repo.ListAllSFTPMounts(ctx); err == nil {
			sftpStatus.Total = len(all)
			for _, m := range all {
				if m.Enabled {
					sftpStatus.Active++
				}
			}
		}
		if all, err := s.repo.ListAllWebDAVMounts(ctx); err == nil {
			webdavExtStatus.Total = len(all)
			for _, m := range all {
				if m.Enabled {
					webdavExtStatus.Active++
				}
			}
		}
	}
	if s3Enabled {
		if acc, err := s.repo.ListAccessibleS3Mounts(ctx, u.ID, isAdmin); err == nil {
			s3Status.Accessible = len(acc)
		}
	}
	if sftpEnabled {
		if acc, err := s.repo.ListAccessibleSFTPMounts(ctx, u.ID, isAdmin); err == nil {
			sftpStatus.Accessible = len(acc)
		}
	}
	if webdavMountsEnabled {
		if acc, err := s.repo.ListAccessibleWebDAVMounts(ctx, u.ID, isAdmin); err == nil {
			webdavExtStatus.Accessible = len(acc)
		}
	}

	// Activité récente
	var recentAudit []db.AuditEntry
	if isAdmin {
		recentAudit, _ = s.repo.ListAllAudit(ctx, dashPrefs.RecentActivityLimit)
	} else {
		recentAudit, _ = s.repo.ListUserAudit(ctx, u.ID, dashPrefs.RecentActivityLimit)
	}
	if recentAudit == nil {
		recentAudit = []db.AuditEntry{}
	}

	var adminSummary *dashboardAdminSummary
	if isAdmin {
		if g, err := s.repo.GetAdminGlobalStats(ctx, now); err == nil {
			uptime := int64(time.Since(s.startedAt).Seconds())
			if uptime < 0 {
				uptime = 0
			}
			adminSummary = &dashboardAdminSummary{
				TotalUsers:        g.TotalUsers,
				TotalFiles:        g.TotalFiles,
				TotalFolders:      g.TotalFolders,
				TotalStorageBytes: g.TotalStorageBytes,
				TotalShares:       g.TotalShares,
				UptimeSeconds:     uptime,
			}
		}
	}

	diskTotal, diskFree := s.diskSpace()

	// Statut Antivirus ClamAV
	avCfg := s.loadAntivirusConfig(ctx)

	// Statut des sauvegardes automatiques quotidiennes (admin uniquement)
	var autoBackup map[string]any
	if isAdmin && strings.TrimSpace(s.cfg.DataDir) != "" {
		backupDir := filepath.Join(s.cfg.DataDir, "backups")
		count := 0
		var lastAt int64
		if entries, err := os.ReadDir(backupDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasPrefix(e.Name(), "flexycloud-auto-") && strings.HasSuffix(e.Name(), ".db") {
					count++
					if info, ierr := e.Info(); ierr == nil {
						if mt := info.ModTime().Unix(); mt > lastAt {
							lastAt = mt
						}
					}
				}
			}
		}
		autoBackup = map[string]any{
			"count":  count,
			"max":    7,
			"lastAt": lastAt,
		}
	}

	// Résumé des tâches de synchronisation de l'utilisateur
	syncSummary := map[string]any{
		"total":   0,
		"enabled": 0,
		"running": 0,
		"errors":  0,
		"jobs":    []syncJobResponse{},
	}
	if jobs, err := s.repo.ListSyncJobsByUser(ctx, u.ID); err == nil && len(jobs) > 0 {
		enriched := make([]syncJobResponse, 0, len(jobs))
		enabledCount, runningCount, errorCount := 0, 0, 0
		for _, j := range jobs {
			ej := s.enrichSyncJob(ctx, u, j)
			if ej.Enabled {
				enabledCount++
			}
			if ej.Running || ej.LastStatus == "running" {
				runningCount++
			} else if ej.LastStatus == "error" {
				errorCount++
			}
			enriched = append(enriched, ej)
		}
		// Priorité d'affichage : en cours > en erreur > actifs récents
		sort.SliceStable(enriched, func(i, j int) bool {
			rank := func(x syncJobResponse) int {
				if x.Running || x.LastStatus == "running" {
					return 0
				}
				if x.LastStatus == "error" {
					return 1
				}
				if x.Enabled {
					return 2
				}
				return 3
			}
			ri, rj := rank(enriched[i]), rank(enriched[j])
			if ri != rj {
				return ri < rj
			}
			var ti, tj int64
			if enriched[i].LastRunAt != nil {
				ti = *enriched[i].LastRunAt
			}
			if enriched[j].LastRunAt != nil {
				tj = *enriched[j].LastRunAt
			}
			return ti > tj
		})
		preview := enriched
		if len(preview) > 4 {
			preview = preview[:4]
		}
		syncSummary = map[string]any{
			"total":   len(jobs),
			"enabled": enabledCount,
			"running": runningCount,
			"errors":  errorCount,
			"jobs":    preview,
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"storage": map[string]any{
			"usedBytes":      stats.ActiveBytes + stats.TrashBytes,
			"activeBytes":    stats.ActiveBytes,
			"trashBytes":     stats.TrashBytes,
			"quotaBytes":     u.QuotaBytes,
			"diskTotalBytes": diskTotal,
			"diskFreeBytes":  diskFree,
		},
		"counts": map[string]any{
			"files":           stats.ActiveFiles,
			"folders":         stats.ActiveFolders,
			"favorites":       stats.Favorites,
			"shares":          stats.Shares,
			"shareDownloads":  stats.ShareDownloads,
			"trash":           stats.TrashFiles + stats.TrashFolders,
			"recentUploads7d": stats.RecentUploads7d,
			"appPasswords":    stats.AppPasswords,
			"activeSessions":  stats.ActiveSessions,
		},
		"categories": stats.Categories,
		"services": map[string]any{
			"webdavServer":       map[string]bool{"enabled": webdavServerEnabled},
			"s3":                 s3Status,
			"sftp":               sftpStatus,
			"webdavMounts":       webdavExtStatus,
			"antivirus":          map[string]any{"enabled": avCfg.Enabled, "mode": avCfg.Mode},
			"autoBackup":         autoBackup,
			"totpEnabled":        u.TOTPEnabled,
			"trashRetentionDays": s.defaultTrashRetentionDays(ctx),
		},
		"sync":        syncSummary,
		"admin":       adminSummary,
		"recentFiles": recentFiles,
		"folderPaths": folderPaths,
		"recentAudit": recentAudit,
	})
}
