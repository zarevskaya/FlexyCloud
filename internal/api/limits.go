package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
)

const (
	minUploadMB = 1
	maxUploadMB = 102400 // 100 Go
)

// maxUploadBytes retourne la taille maximale d'envoi configurée dans l'interface (app_settings),
// ou la valeur issue du .env (MAX_UPLOAD_MB) si aucune surcharge n'a été enregistrée.
func (s *Server) maxUploadBytes(ctx context.Context) int64 {
	settings, err := s.repo.GetAppSettings(ctx)
	if err == nil {
		if raw, ok := settings["max_upload_mb"]; ok && strings.TrimSpace(raw) != "" {
			if mb, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && mb >= minUploadMB && mb <= maxUploadMB {
				return int64(mb) * 1024 * 1024
			}
		}
	}
	return s.cfg.MaxUploadBytes
}

// defaultTrashRetentionDays retourne la rétention par défaut de la corbeille (en jours)
// configurée dans l'interface, ou la valeur du .env (TRASH_RETENTION_DAYS).
func (s *Server) defaultTrashRetentionDays(ctx context.Context) int {
	settings, err := s.repo.GetAppSettings(ctx)
	if err == nil {
		if raw, ok := settings["trash_retention_days"]; ok && strings.TrimSpace(raw) != "" {
			if days, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && days >= 0 && days <= 3650 {
				return days
			}
		}
	}
	return s.cfg.TrashRetentionDays
}

func (s *Server) handleAdminGetLimits(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	curMaxBytes := s.maxUploadBytes(ctx)
	curTrashDays := s.defaultTrashRetentionDays(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"maxUploadMB":               int(curMaxBytes / (1024 * 1024)),
		"envMaxUploadMB":            int(s.cfg.MaxUploadBytes / (1024 * 1024)),
		"defaultTrashRetentionDays": curTrashDays,
		"envTrashRetentionDays":     s.cfg.TrashRetentionDays,
	})
}

func (s *Server) handleAdminUpdateLimits(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MaxUploadMB               *int `json:"maxUploadMB"`
		DefaultTrashRetentionDays *int `json:"defaultTrashRetentionDays"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}

	if body.MaxUploadMB != nil {
		v := *body.MaxUploadMB
		if v < minUploadMB || v > maxUploadMB {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "taille max d'envoi : entre 1 Mo et 102400 Mo (100 Go)"})
			return
		}
		if err := s.repo.SetAppSetting(r.Context(), "max_upload_mb", strconv.Itoa(v)); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
			return
		}
	}

	if body.DefaultTrashRetentionDays != nil {
		d := *body.DefaultTrashRetentionDays
		if d < 0 || d > 3650 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rétention corbeille : entre 0 (désactivé) et 3650 jours"})
			return
		}
		if err := s.repo.SetAppSetting(r.Context(), "trash_retention_days", strconv.Itoa(d)); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
			return
		}
	}

	actor := currentUser(r)
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.limits.update", "limites d'envoi et corbeille", true)
	s.handleAdminGetLimits(w, r)
}
