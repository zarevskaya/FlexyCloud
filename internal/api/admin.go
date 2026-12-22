package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
)

// nullableInt64 distingue un quota absent, explicitement null (illimité), ou défini (> 0).
type nullableInt64 struct {
	Set   bool
	Value *int64
}

func (n *nullableInt64) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var v int64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.repo.ListUsersAdmin(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des utilisateurs impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username   string        `json:"username"`
		Password   string        `json:"password"`
		Role       string        `json:"role"`
		QuotaBytes nullableInt64 `json:"quotaBytes"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	username := strings.TrimSpace(body.Username)
	if !usernameRe.MatchString(username) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant : 2 à 32 caractères (lettres, chiffres, . _ -)"})
		return
	}
	if len(body.Password) < 12 || len(body.Password) > 256 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe : 12 caractères minimum"})
		return
	}
	role := strings.TrimSpace(body.Role)
	if role == "" {
		role = "user"
	}
	if role != "user" && role != "admin" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rôle invalide (user ou admin)"})
		return
	}
	var quota *int64
	if body.QuotaBytes.Set && body.QuotaBytes.Value != nil {
		if *body.QuotaBytes.Value <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "le quota doit être positif (ou vide pour illimité)"})
			return
		}
		quota = body.QuotaBytes.Value
	}

	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	u := db.User{
		ID:           uuid.NewString(),
		Username:     username,
		PasswordHash: hash,
		AuthProvider: "local",
		Role:         role,
		QuotaBytes:   quota,
	}
	if err := s.repo.CreateUser(r.Context(), u); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "cet identifiant existe déjà"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création impossible"})
		return
	}
	actor := currentUser(r)
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.user.create", u.Username+" ("+u.Role+")", true)
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant utilisateur invalide"})
		return
	}
	target, err := s.repo.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "utilisateur introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	var body struct {
		Role               *string       `json:"role"`
		QuotaBytes         nullableInt64 `json:"quotaBytes"`
		Password           *string       `json:"password"`
		TrashAutoEmpty     *bool         `json:"trashAutoEmpty"`
		TrashRetentionDays *int          `json:"trashRetentionDays"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}

	newRole := target.Role
	if body.Role != nil {
		rVal := strings.TrimSpace(*body.Role)
		if rVal != "user" && rVal != "admin" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rôle invalide (user ou admin)"})
			return
		}
		if target.Role == "admin" && rVal != "admin" {
			admins, err := s.repo.CountAdmins(r.Context())
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
				return
			}
			if admins <= 1 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "impossible de retirer le rôle du dernier administrateur"})
				return
			}
		}
		newRole = rVal
	}

	newQuota := target.QuotaBytes
	if body.QuotaBytes.Set {
		if body.QuotaBytes.Value != nil && *body.QuotaBytes.Value <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "le quota doit être positif (ou null pour illimité)"})
			return
		}
		newQuota = body.QuotaBytes.Value
	}

	var newHash *string
	if body.Password != nil && *body.Password != "" {
		if len(*body.Password) < 12 || len(*body.Password) > 256 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe : 12 caractères minimum"})
			return
		}
		h, err := auth.HashPassword(*body.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		newHash = &h
	}

	updated, err := s.repo.UpdateUserAdmin(r.Context(), id, newRole, newQuota, newHash)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	if body.TrashAutoEmpty != nil || body.TrashRetentionDays != nil {
		curPrefs := parseUserPreferences(target)
		if body.TrashAutoEmpty != nil {
			curPrefs.TrashAutoEmpty = *body.TrashAutoEmpty
		}
		if body.TrashRetentionDays != nil {
			curPrefs.TrashRetentionDays = *body.TrashRetentionDays
		}
		curPrefs = normalizePreferences(curPrefs)
		toSave := curPrefs
		toSave.HasWallpaper = false
		if raw, mErr := json.Marshal(toSave); mErr == nil {
			_ = s.repo.UpdateUserPreferences(r.Context(), id, string(raw))
		}
	}
	if newHash != nil {
		except := ""
		if id == actor.ID {
			except = currentSessionHash(r)
		}
		_ = s.repo.DeleteUserSessions(r.Context(), id, except)
	}
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.user.update", updated.Username+" ("+updated.Role+")", true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant utilisateur invalide"})
		return
	}
	if id == actor.ID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "impossible de supprimer votre propre compte"})
		return
	}
	target, _ := s.repo.GetUserByID(r.Context(), id)
	keys, err := s.repo.DeleteUserAndCollectKeys(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "utilisateur introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	for _, k := range keys {
		if err := s.store.Delete(r.Context(), k); err != nil {
			s.log.Warn("suppression blob utilisateur échouée", "key", k, "error", err)
		}
		if s.thumbs != nil {
			s.thumbs.Delete(k)
		}
	}
	uid := actor.ID
	name := target.Username
	if name == "" {
		name = id
	}
	s.audit(r, &uid, actor.Username, "admin.user.delete", name, true)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "blobsRemoved": len(keys)})
}
