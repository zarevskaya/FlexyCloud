package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"cloud/internal/auth"
	"cloud/internal/db"
)

/* ---------- Mot de passe ---------- */

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	rlKey := "acct-sec:" + u.ID
	if !s.limiter.Reserve(rlKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release(rlKey)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.NewPassword) < 12 || len(body.NewPassword) > 256 {
		s.limiter.Release(rlKey)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "le nouveau mot de passe doit contenir au moins 12 caractères"})
		return
	}
	if !auth.VerifyPassword(body.CurrentPassword, u.PasswordHash) {
		uid := u.ID
		s.audit(r, &uid, u.Username, "account.password", "mot de passe actuel incorrect", false)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe actuel incorrect"})
		return
	}
	s.limiter.Clear(rlKey)
	hash, err := auth.HashPassword(body.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	if err := s.repo.UpdateUserPassword(r.Context(), u.ID, hash); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	// Révoque toutes les autres sessions actives de cet utilisateur
	_ = s.repo.DeleteUserSessions(r.Context(), u.ID, currentSessionHash(r))
	uid := u.ID
	s.audit(r, &uid, u.Username, "account.password", "mot de passe modifié", true)
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

/* ---------- Sessions actives ---------- */

type sessionView struct {
	ID         string `json:"id"`
	IP         string `json:"ip"`
	UserAgent  string `json:"userAgent"`
	CreatedAt  int64  `json:"createdAt"`
	LastSeenAt int64  `json:"lastSeenAt"`
	ExpiresAt  int64  `json:"expiresAt"`
	Current    bool   `json:"current"`
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	curHash := currentSessionHash(r)
	sessions, err := s.repo.ListUserSessions(r.Context(), u.ID, time.Now().Unix())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des sessions impossible"})
		return
	}
	out := make([]sessionView, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, sessionView{
			ID:         sess.TokenHash,
			IP:         sess.IP,
			UserAgent:  sess.UserAgent,
			CreatedAt:  sess.CreatedAt,
			LastSeenAt: sess.LastSeenAt,
			ExpiresAt:  sess.ExpiresAt,
			Current:    sess.TokenHash == curHash,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	if len(id) != 64 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de session invalide"})
		return
	}
	if err := s.repo.DeleteUserSessionByHash(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "session introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "révocation impossible"})
		return
	}
	if id == currentSessionHash(r) {
		s.auth.ClearSessionCookie(w, s.isHTTPS(r))
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "account.sessions.revoke", "session révoquée", true)
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
}

func (s *Server) handleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := s.repo.DeleteUserSessions(r.Context(), u.ID, currentSessionHash(r)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "révocation impossible"})
		return
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "account.sessions.revoke", "tous les autres appareils", true)
	writeJSON(w, http.StatusOK, map[string]bool{"revokedOthers": true})
}

/* ---------- Double authentification (2FA TOTP) ---------- */

func (s *Server) encryptTOTPSecret(userID, secret string) (string, error) {
	if s.s3Secrets == nil {
		return secret, nil
	}
	return s.s3Secrets.Encrypt("totp:"+userID, secret)
}

func (s *Server) decryptTOTPSecret(userID, stored string) (string, bool) {
	if stored == "" {
		return "", false
	}
	if strings.HasPrefix(stored, "v1:") {
		if s.s3Secrets == nil {
			return "", false
		}
		plain, err := s.s3Secrets.Decrypt("totp:"+userID, stored)
		if err != nil {
			return "", false
		}
		return plain, true
	}
	// Compatibilité ascendante avec les secrets 2FA existants en base32 non chiffré
	return stored, true
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u.TOTPEnabled {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "la double authentification est déjà active"})
		return
	}
	rlKey := "acct-sec:" + u.ID
	if !s.limiter.Reserve(rlKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release(rlKey)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if !auth.VerifyPassword(body.Password, u.PasswordHash) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe incorrect"})
		return
	}
	s.limiter.Clear(rlKey)

	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération 2FA impossible"})
		return
	}
	storedSecret, err := s.encryptTOTPSecret(u.ID, secret)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement 2FA impossible"})
		return
	}
	if err := s.repo.SetUserTOTPPending(r.Context(), u.ID, storedSecret); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
		return
	}
	issuer := "Cloud"
	if s.cfg.Domain != "" {
		issuer = "Cloud (" + s.cfg.Domain + ")"
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"secret":     secret,
		"otpauthUrl": auth.BuildOTPAuthURL(issuer, u.Username, secret),
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u.TOTPEnabled {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "la double authentification est déjà active"})
		return
	}
	if u.TOTPSecret == nil || *u.TOTPSecret == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "lancez d'abord la configuration 2FA"})
		return
	}
	rlKey := "totp-enable:" + u.ID
	if !s.limiter.Reserve(rlKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release(rlKey)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	plainSecret, okDec := s.decryptTOTPSecret(u.ID, *u.TOTPSecret)
	if !okDec {
		s.limiter.Release(rlKey)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture secret 2FA impossible"})
		return
	}
	step, ok := auth.ValidateTOTP(plainSecret, body.Code, time.Now())
	if !ok || !s.totpGuard.Accept(u.ID, step) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "code 2FA invalide"})
		return
	}
	s.limiter.Clear(rlKey)

	plainCodes, hashes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération des codes de secours impossible"})
		return
	}
	rawHashes, _ := json.Marshal(hashes)
	if err := s.repo.EnableUserTOTP(r.Context(), u.ID, string(rawHashes)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "activation impossible"})
		return
	}
	// Déconnecte les autres sessions ouvertes avant l'activation 2FA
	_ = s.repo.DeleteUserSessions(r.Context(), u.ID, currentSessionHash(r))
	uid := u.ID
	s.audit(r, &uid, u.Username, "account.totp.enable", "double authentification activée", true)

	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":       true,
		"recoveryCodes": plainCodes,
	})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if !u.TOTPEnabled {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "la double authentification n'est pas active"})
		return
	}
	rlKey := "acct-sec:" + u.ID
	if !s.limiter.Reserve(rlKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}
	var body struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release(rlKey)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if !auth.VerifyPassword(body.Password, u.PasswordHash) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe incorrect"})
		return
	}
	if !s.verifyUserSecondFactor(r, u, strings.TrimSpace(body.Code)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "code 2FA ou code de secours incorrect"})
		return
	}
	s.limiter.Clear(rlKey)
	if err := s.repo.DisableUserTOTP(r.Context(), u.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "désactivation impossible"})
		return
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "account.totp.disable", "double authentification désactivée", true)
	writeJSON(w, http.StatusOK, map[string]bool{"disabled": true})
}
