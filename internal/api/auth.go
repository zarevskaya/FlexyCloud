package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{2,32}$`)

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	https := s.isHTTPS(r)
	tok := s.auth.ReadToken(r, https)
	var user *db.User
	var prefs *UserPreferences
	if tok != "" {
		if u, _, err := s.auth.ValidateSession(r.Context(), tok, false); err == nil {
			user = &u
			p := parseUserPreferences(u)
			prefs = &p
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":           AppVersion,
		"setup":             s.auth.SetupPending(),
		"loggedIn":          user != nil,
		"user":              user,
		"preferences":       prefs,
		"branding":          s.loadBranding(r.Context()),
		"oidc":              s.publicOIDCStatus(r.Context()),
		"passkeysAvailable": s.hasRegisteredPasskeys(r),
	})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.auth.SetupPending() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": auth.ErrSetupDone.Error()})
		return
	}
	ip := s.clientIP(r)
	if !s.limiter.Reserve("setup:" + ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}

	var body struct {
		Code     string `json:"code"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if !s.auth.VerifySetupCode(body.Code) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "code d'installation incorrect (consultez docker logs)"})
		return
	}
	user := strings.TrimSpace(body.Username)
	if !usernameRe.MatchString(user) {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant : 2 à 32 caractères (lettres, chiffres, . _ -)"})
		return
	}
	if len(body.Password) < 12 || len(body.Password) > 256 {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe : 12 caractères minimum"})
		return
	}

	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	u := db.User{
		ID:           uuid.NewString(),
		Username:     user,
		PasswordHash: hash,
		AuthProvider: "local",
		Role:         "admin",
	}
	if err := s.repo.CreateUser(r.Context(), u); err != nil {
		s.limiter.Release("setup:" + ip)
		if errors.Is(err, db.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "un compte existe déjà"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du compte impossible"})
		return
	}
	s.auth.CompleteSetup()
	s.limiter.Clear("setup:" + ip)

	tok, err := s.auth.StartSession(r.Context(), u.ID, ip, r.UserAgent())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session impossible"})
		return
	}
	s.auth.SetSessionCookie(w, tok, s.isHTTPS(r))
	uid := u.ID
	s.audit(r, &uid, u.Username, "auth.setup", "compte administrateur initial", true)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.auth.SetupPending() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": auth.ErrSetupRequired.Error()})
		return
	}
	ip := s.clientIP(r)
	if !s.limiter.Reserve("ip:" + ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		OTP      string `json:"otp"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release("ip:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	acctKey := "acct:" + strings.ToLower(strings.TrimSpace(body.Username))
	if body.Username != "" && !s.limiter.Reserve(acctKey) {
		s.limiter.Release("ip:" + ip)
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais sur ce compte, réessayez plus tard"})
		return
	}

	u, err := s.auth.Authenticate(r.Context(), strings.TrimSpace(body.Username), body.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			s.audit(r, nil, strings.TrimSpace(body.Username), "auth.login", "identifiants incorrects", false)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": auth.ErrInvalidCredentials.Error()})
			return
		}
		s.limiter.Release("ip:" + ip)
		if body.Username != "" {
			s.limiter.Release(acctKey)
		}
		if errors.Is(err, auth.ErrAuthBusy) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	// Vérification 2FA TOTP ou code de secours (la réservation du rate-limiter reste active en cas d'échec)
	if u.TOTPEnabled {
		otp := strings.TrimSpace(body.OTP)
		if otp == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":        "code 2FA requis",
				"totpRequired": true,
			})
			return
		}
		if !s.verifyUserSecondFactor(r, u, otp) {
			uid := u.ID
			s.audit(r, &uid, u.Username, "auth.login", "code 2FA invalide", false)
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":        "code 2FA incorrect",
				"totpRequired": true,
			})
			return
		}
	}

	s.limiter.Clear("ip:" + ip)
	s.limiter.Clear(acctKey)

	tok, err := s.auth.StartSession(r.Context(), u.ID, ip, r.UserAgent())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session impossible"})
		return
	}
	s.auth.SetSessionCookie(w, tok, s.isHTTPS(r))
	uid := u.ID
	s.audit(r, &uid, u.Username, "auth.login", "connexion réussie", true)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	https := s.isHTTPS(r)
	if tok := s.auth.ReadToken(r, https); tok != "" {
		if u, _, err := s.auth.ValidateSession(r.Context(), tok, false); err == nil {
			uid := u.ID
			s.audit(r, &uid, u.Username, "auth.logout", "déconnexion", true)
		}
		_ = s.auth.EndSession(r.Context(), tok)
	}
	s.auth.ClearSessionCookie(w, https)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	used, err := s.repo.UserUsedBytes(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":      u,
		"usedBytes": used,
	})
}

func (s *Server) verifyUserSecondFactor(r *http.Request, u db.User, code string) bool {
	if u.TOTPSecret != nil && *u.TOTPSecret != "" {
		if plainSecret, okDec := s.decryptTOTPSecret(u.ID, *u.TOTPSecret); okDec {
			if step, ok := auth.ValidateTOTP(plainSecret, code, time.Now()); ok {
				if s.totpGuard.Accept(u.ID, step) {
					return true
				}
				return false
			}
		}
	}
	if u.TOTPRecoveryHashes != nil && *u.TOTPRecoveryHashes != "" {
		var hashes []string
		if err := json.Unmarshal([]byte(*u.TOTPRecoveryHashes), &hashes); err == nil {
			if remaining, ok := auth.ConsumeRecoveryCode(code, hashes); ok {
				b, _ := json.Marshal(remaining)
				_ = s.repo.UpdateUserTOTPRecovery(r.Context(), u.ID, string(b))
				return true
			}
		}
	}
	return false
}
