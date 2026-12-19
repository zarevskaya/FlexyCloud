package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
)

const (
	settingWebDAVEnabled = "webdav_enabled"
	maxAppPasswords      = 25
)

// isWebDAVEnabled retourne true uniquement si l'administrateur a explicitement activé WebDAV dans les paramètres.
// Par défaut (clé absente ou != "1"), le service WebDAV est strictement désactivé.
func (s *Server) isWebDAVEnabled(ctx context.Context) bool {
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return false
	}
	return settings[settingWebDAVEnabled] == "1"
}

func (s *Server) handleListAppPasswords(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	list, err := s.repo.ListUserAppPasswords(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des mots de passe d'application impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"webdavEnabled":   s.isWebDAVEnabled(r.Context()),
		"canToggleWebDAV": u.Role == "admin",
		"passwords":       list,
	})
}

func (s *Server) handleCreateAppPassword(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom d'appareil requis (1 à 80 caractères)"})
		return
	}
	for _, ch := range name {
		if ch < 32 || ch == 127 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "caractères de contrôle interdits dans le nom"})
			return
		}
	}

	// Vérification du mot de passe du compte (anti-escalade en cas d'écran déverrouillé) + limitation de débit
	ipKey := "apppass:" + s.clientIP(r)
	if !s.limiter.Reserve(ipKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop de tentatives, réessayez plus tard"})
		return
	}
	if !auth.VerifyPassword(req.Password, u.PasswordHash) {
		s.audit(r, &u.ID, u.Username, "account.app_password.create", name, false)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe du compte incorrect"})
		return
	}
	s.limiter.Clear(ipKey)

	existing, err := s.repo.ListUserAppPasswords(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "vérification impossible"})
		return
	}
	if len(existing) >= maxAppPasswords {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limite atteinte (25 mots de passe d'application maximum)"})
		return
	}

	plain, prefix, hash, err := auth.GenerateAppPassword()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération du secret impossible"})
		return
	}

	item := db.AppPassword{
		ID:         uuid.NewString(),
		UserID:     u.ID,
		Name:       name,
		Prefix:     prefix,
		SecretHash: hash,
		Scope:      "webdav",
		CreatedAt:  time.Now().Unix(),
	}
	if err := s.repo.CreateAppPassword(r.Context(), item); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
		return
	}

	s.audit(r, &u.ID, u.Username, "account.app_password.create", name, true)
	writeJSON(w, http.StatusCreated, map[string]any{
		"item":   item,
		"secret": plain,
	})
}

func (s *Server) handleDeleteAppPassword(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant manquant"})
		return
	}
	if err := s.repo.DeleteAppPassword(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "mot de passe d'application introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "révocation impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "account.app_password.revoke", id, true)
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
}

func (s *Server) handleAdminToggleWebDAV(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	val := "0"
	state := "disabled"
	if req.Enabled {
		val = "1"
		state = "enabled"
	}
	if err := s.repo.SetAppSetting(r.Context(), settingWebDAVEnabled, val); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.webdav.toggle", state, true)
	writeJSON(w, http.StatusOK, map[string]bool{"webdavEnabled": req.Enabled})
}
