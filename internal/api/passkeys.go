package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
)

type passkeySessionEntry struct {
	data      *webauthn.SessionData
	userID    string // renseigné pour l'enregistrement, vide pour le login découvrable
	expiresAt time.Time
}

type passkeySessionStore struct {
	mu      sync.Mutex
	entries map[string]passkeySessionEntry
}

func newPasskeySessionStore() *passkeySessionStore {
	return &passkeySessionStore{entries: make(map[string]passkeySessionEntry)}
}

func (st *passkeySessionStore) put(userID string, data *webauthn.SessionData) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	for k, v := range st.entries {
		if now.After(v.expiresAt) {
			delete(st.entries, k)
		}
	}
	if len(st.entries) >= 1024 {
		// Purge les plus anciennes pour éviter tout déni de mémoire
		for k := range st.entries {
			delete(st.entries, k)
			if len(st.entries) < 512 {
				break
			}
		}
	}
	id := uuid.NewString()
	st.entries[id] = passkeySessionEntry{
		data:      data,
		userID:    userID,
		expiresAt: now.Add(5 * time.Minute),
	}
	return id
}

func (st *passkeySessionStore) pop(id string) (passkeySessionEntry, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	e, ok := st.entries[id]
	if !ok {
		return passkeySessionEntry{}, false
	}
	delete(st.entries, id)
	if time.Now().After(e.expiresAt) {
		return passkeySessionEntry{}, false
	}
	return e, true
}

// webauthnUser adapte db.User + []db.Passkey à l'interface webauthn.User.
type webauthnUser struct {
	u    db.User
	keys []db.Passkey
}

func (w webauthnUser) WebAuthnID() []byte          { return []byte(w.u.ID) }
func (w webauthnUser) WebAuthnName() string        { return w.u.Username }
func (w webauthnUser) WebAuthnDisplayName() string { return w.u.Username }

func (w webauthnUser) WebAuthnCredentials() []webauthn.Credential {
	creds := make([]webauthn.Credential, 0, len(w.keys))
	for _, k := range w.keys {
		var transports []protocol.AuthenticatorTransport
		_ = json.Unmarshal([]byte(k.TransportsJSON), &transports)
		creds = append(creds, webauthn.Credential{
			ID:              k.CredentialID,
			PublicKey:       k.PublicKey,
			AttestationType: k.AttestationType,
			Transport:       transports,
			Flags: webauthn.CredentialFlags{
				BackupEligible: k.BackupEligible,
				BackupState:    k.BackupState,
			},
			Authenticator: webauthn.Authenticator{
				AAGUID:       k.AAGUID,
				SignCount:    k.SignCount,
				CloneWarning: k.CloneWarning,
			},
		})
	}
	return creds
}

func (s *Server) newWebAuthnForRequest(r *http.Request) (*webauthn.WebAuthn, error) {
	host := r.Host
	rpID := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		rpID = h
	}
	scheme := "http"
	if s.isHTTPS(r) {
		scheme = "https"
	}
	origin := scheme + "://" + host
	brand := s.loadBranding(r.Context())
	displayName := brand.AppName
	if displayName == "" {
		displayName = "FlexyCloud"
	}

	return webauthn.New(&webauthn.Config{
		RPDisplayName: displayName,
		RPID:          rpID,
		RPOrigins:     []string{origin},
	})
}

func (s *Server) handleListPasskeys(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	keys, err := s.repo.ListUserPasskeys(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des clés d'accès impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": keys})
}

func (s *Server) handlePasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	wa, err := s.newWebAuthnForRequest(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration WebAuthn invalide"})
		return
	}
	keys, err := s.repo.ListUserPasskeys(ctx, u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des clés existantes impossible"})
		return
	}
	wu := webauthnUser{u: u, keys: keys}
	exclude := make([]protocol.CredentialDescriptor, 0, len(keys))
	for _, k := range keys {
		exclude = append(exclude, protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: k.CredentialID,
		})
	}
	opts, session, err := wa.BeginRegistration(
		wu,
		webauthn.WithExclusions(exclude),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementPreferred),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationPreferred,
		}),
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "initialisation de la clé impossible"})
		return
	}
	sessionID := s.passkeys.put(u.ID, session)
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId": sessionID,
		"options":   opts,
	})
}

func (s *Server) handlePasskeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	var body struct {
		SessionID  string          `json:"sessionId"`
		Name       string          `json:"name"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête invalide"})
		return
	}
	entry, ok := s.passkeys.pop(body.SessionID)
	if !ok || entry.userID != u.ID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session d'enregistrement expirée ou invalide"})
		return
	}

	wa, err := s.newWebAuthnForRequest(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration WebAuthn invalide"})
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(body.Credential))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "réponse WebAuthn invalide"})
		return
	}

	keys, err := s.repo.ListUserPasskeys(ctx, u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	wu := webauthnUser{u: u, keys: keys}
	cred, err := wa.CreateCredential(wu, *entry.data, parsed)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "vérification de la clé refusée"})
		return
	}

	name := sanitizeBrandText(body.Name, 64)
	if name == "" {
		name = "Passkey"
	}
	transportsBytes, _ := json.Marshal(cred.Transport)
	rec := db.Passkey{
		ID:              uuid.NewString(),
		UserID:          u.ID,
		CredentialID:    cred.ID,
		PublicKey:       cred.PublicKey,
		AttestationType: cred.AttestationType,
		AAGUID:          cred.Authenticator.AAGUID,
		SignCount:       cred.Authenticator.SignCount,
		CloneWarning:    cred.Authenticator.CloneWarning,
		BackupEligible:  cred.Flags.BackupEligible,
		BackupState:     cred.Flags.BackupState,
		TransportsJSON:  string(transportsBytes),
		Name:            name,
		CreatedAt:       time.Now().Unix(),
	}
	if err := s.repo.CreatePasskey(ctx, rec); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "cette clé est déjà enregistrée"})
		return
	}
	s.audit(r, &u.ID, u.Username, "passkey.register", rec.Name, true)
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleRenamePasskey(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête invalide"})
		return
	}
	name := sanitizeBrandText(body.Name, 64)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom requis"})
		return
	}
	if err := s.repo.RenamePasskey(r.Context(), u.ID, id, name); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "clé introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "renommage impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}

func (s *Server) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}
	// Confirmation par mot de passe pour les comptes locaux
	if u.AuthProvider == "" || u.AuthProvider == "local" {
		var body struct {
			Password string `json:"password"`
		}
		if err := readJSON(w, r, &body); err != nil || body.Password == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe requis pour supprimer une clé d'accès"})
			return
		}
		if !auth.VerifyPassword(body.Password, u.PasswordHash) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe incorrect"})
			return
		}
	}
	if err := s.repo.DeletePasskey(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "clé introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "passkey.delete", id, true)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if s.auth.SetupPending() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": auth.ErrSetupRequired.Error()})
		return
	}
	ip := s.clientIP(r)
	if !s.limiter.Reserve("passkey-begin:" + ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop de tentatives, réessayez dans quelques minutes"})
		return
	}
	s.limiter.Release("passkey-begin:" + ip)

	wa, err := s.newWebAuthnForRequest(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration WebAuthn invalide"})
		return
	}
	opts, session, err := wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationPreferred),
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "initialisation de la connexion impossible"})
		return
	}
	sessionID := s.passkeys.put("", session)
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId": sessionID,
		"options":   opts,
	})
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if s.auth.SetupPending() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": auth.ErrSetupRequired.Error()})
		return
	}
	ip := s.clientIP(r)
	if !s.limiter.Reserve("passkey-login:" + ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}

	var body struct {
		SessionID  string          `json:"sessionId"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release("passkey-login:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête invalide"})
		return
	}
	entry, ok := s.passkeys.pop(body.SessionID)
	if !ok || entry.userID != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session de connexion expirée ou invalide"})
		return
	}

	wa, err := s.newWebAuthnForRequest(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "configuration WebAuthn invalide"})
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(body.Credential))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "réponse WebAuthn invalide"})
		return
	}

	ctx := r.Context()
	var matchedUser db.User
	var matchedKey db.Passkey

	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		pk, err := s.repo.GetPasskeyByCredentialID(ctx, rawID)
		if err != nil {
			return nil, err
		}
		if len(userHandle) > 0 && string(userHandle) != pk.UserID {
			return nil, errors.New("user handle mismatch")
		}
		u, err := s.repo.GetUserByID(ctx, pk.UserID)
		if err != nil {
			return nil, err
		}
		keys, err := s.repo.ListUserPasskeys(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		matchedUser = u
		matchedKey = pk
		return webauthnUser{u: u, keys: keys}, nil
	}

	cred, err := wa.ValidateDiscoverableLogin(handler, *entry.data, parsed)
	if err != nil {
		s.audit(r, nil, "passkey", "auth.passkey_login", "vérification échouée", false)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentification par clé d'accès refusée"})
		return
	}
	if cred.Authenticator.CloneWarning {
		uid := matchedUser.ID
		s.audit(r, &uid, matchedUser.Username, "auth.passkey_login", "alerte clonage de clé", false)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "clé d'accès suspecte (clonage détecté)"})
		return
	}

	_ = s.repo.UpdatePasskeyUsage(
		ctx,
		matchedKey.ID,
		cred.Authenticator.SignCount,
		cred.Authenticator.CloneWarning,
		cred.Flags.BackupEligible,
		cred.Flags.BackupState,
		time.Now().Unix(),
	)

	s.limiter.Clear("passkey-login:" + ip)
	tok, err := s.auth.StartSession(ctx, matchedUser.ID, ip, r.UserAgent())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session impossible"})
		return
	}
	s.auth.SetSessionCookie(w, tok, s.isHTTPS(r))
	uid := matchedUser.ID
	s.audit(r, &uid, matchedUser.Username, "auth.passkey_login", matchedKey.Name, true)
	writeJSON(w, http.StatusOK, map[string]any{"user": matchedUser})
}

func (s *Server) hasRegisteredPasskeys(r *http.Request) bool {
	n, err := s.repo.CountAllPasskeys(r.Context())
	return err == nil && n > 0
}
