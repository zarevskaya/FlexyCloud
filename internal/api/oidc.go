package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
)

type OIDCConfig struct {
	Enabled         bool   `json:"enabled"`
	ProviderName    string `json:"providerName"`
	IssuerURL       string `json:"issuerUrl"`
	ClientID        string `json:"clientId"`
	ClientSecretEnc string `json:"clientSecretEnc,omitempty"`
	Scopes          string `json:"scopes"`
	AutoCreateUsers bool   `json:"autoCreateUsers"`
}

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

type oidcPendingState struct {
	Verifier  string
	Nonce     string
	Redirect  string
	ExpiresAt time.Time
}

const maxOIDCPendingStates = 1000

var (
	oidcStateMu sync.Mutex
	oidcStates  = make(map[string]oidcPendingState)
	oidcCleanRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

func (s *Server) loadOIDCConfig(ctx context.Context) OIDCConfig {
	cfg := OIDCConfig{
		Enabled:      false,
		ProviderName: "SSO",
		Scopes:       "openid profile email",
	}
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return cfg
	}
	if raw, ok := settings["oidc_config"]; ok && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if strings.TrimSpace(cfg.ProviderName) == "" {
		cfg.ProviderName = "SSO"
	}
	if strings.TrimSpace(cfg.Scopes) == "" {
		cfg.Scopes = "openid profile email"
	}
	return cfg
}

func (s *Server) decryptOIDCSecret(cfg OIDCConfig) string {
	if cfg.ClientSecretEnc == "" || s.s3Secrets == nil {
		return ""
	}
	plain, err := s.s3Secrets.Decrypt("oidc:secret", cfg.ClientSecretEnc)
	if err != nil {
		return ""
	}
	return plain
}

func (s *Server) publicOIDCStatus(ctx context.Context) map[string]any {
	cfg := s.loadOIDCConfig(ctx)
	ready := cfg.Enabled && strings.TrimSpace(cfg.IssuerURL) != "" && strings.TrimSpace(cfg.ClientID) != ""
	return map[string]any{
		"enabled":      ready,
		"providerName": cfg.ProviderName,
	}
}

func newOIDCHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	blocked := []netip.Prefix{
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("fe80::/10"),
		netip.MustParsePrefix("fd00:ec2::254/128"),
	}
	return &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
				if err != nil || len(ips) == 0 {
					return nil, errors.New("résolution DNS OIDC impossible")
				}
				for _, ip := range ips {
					u := ip.Unmap()
					for _, p := range blocked {
						if p.Contains(u) {
							return nil, errors.New("adresse OIDC bloquée par sécurité")
						}
					}
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].Unmap().String(), port))
			},
		},
	}
}

func fetchOIDCDiscovery(ctx context.Context, issuerURL string) (oidcDiscovery, error) {
	base := strings.TrimRight(strings.TrimSpace(issuerURL), "/")
	if base == "" {
		return oidcDiscovery{}, errors.New("URL Issuer OIDC manquante")
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return oidcDiscovery{}, errors.New("URL Issuer OIDC invalide")
	}
	wellKnown := base + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wellKnown, nil)
	if err != nil {
		return oidcDiscovery{}, err
	}
	resp, err := newOIDCHTTPClient().Do(req)
	if err != nil {
		return oidcDiscovery{}, fmt.Errorf("contact fournisseur OIDC impossible : %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return oidcDiscovery{}, fmt.Errorf("découverte OIDC HTTP %d", resp.StatusCode)
	}
	var doc oidcDiscovery
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&doc); err != nil {
		return oidcDiscovery{}, errors.New("document de découverte OIDC invalide")
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.UserinfoEndpoint == "" {
		return oidcDiscovery{}, errors.New("endpoints OIDC incomplets (authorization, token ou userinfo manquant)")
	}
	return doc, nil
}

func (s *Server) oidcCallbackURL(r *http.Request) string {
	scheme := "http"
	if s.isHTTPS(r) {
		scheme = "https"
	}
	host := r.Host
	if s.cfg.Domain != "" {
		host = s.cfg.Domain
		scheme = "https"
	}
	return scheme + "://" + host + "/api/v1/auth/oidc/callback"
}

func randomB64URL(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func redirectOIDCError(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(msg), http.StatusFound)
}

// GET /api/v1/auth/oidc/login
func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	if s.auth.SetupPending() {
		redirectOIDCError(w, r, "Installation initiale non terminée.")
		return
	}
	cfg := s.loadOIDCConfig(r.Context())
	if !cfg.Enabled || cfg.IssuerURL == "" || cfg.ClientID == "" {
		redirectOIDCError(w, r, "La connexion SSO/OIDC n'est pas activée.")
		return
	}
	doc, err := fetchOIDCDiscovery(r.Context(), cfg.IssuerURL)
	if err != nil {
		redirectOIDCError(w, r, "Fournisseur SSO injoignable.")
		return
	}
	state, err := randomB64URL(32)
	if err != nil {
		redirectOIDCError(w, r, "Erreur interne.")
		return
	}
	verifier, err := randomB64URL(32)
	if err != nil {
		redirectOIDCError(w, r, "Erreur interne.")
		return
	}
	nonce, _ := randomB64URL(24)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	cbURL := s.oidcCallbackURL(r)

	now := time.Now()
	oidcStateMu.Lock()
	for k, v := range oidcStates {
		if now.After(v.ExpiresAt) {
			delete(oidcStates, k)
		}
	}
	if len(oidcStates) >= maxOIDCPendingStates {
		oidcStateMu.Unlock()
		redirectOIDCError(w, r, "Trop de connexions SSO en cours, veuillez réessayer.")
		return
	}
	oidcStates[state] = oidcPendingState{
		Verifier:  verifier,
		Nonce:     nonce,
		Redirect:  cbURL,
		ExpiresAt: now.Add(10 * time.Minute),
	}
	oidcStateMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     "fc_oidc_state",
		Value:    state,
		Path:     "/api/v1/auth/oidc",
		HttpOnly: true,
		Secure:   s.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})

	q := url.Values{
		"client_id":             {cfg.ClientID},
		"redirect_uri":          {cbURL},
		"response_type":         {"code"},
		"scope":                 {cfg.Scopes},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	sep := "?"
	if strings.Contains(doc.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	http.Redirect(w, r, doc.AuthorizationEndpoint+sep+q.Encode(), http.StatusFound)
}

// GET /api/v1/auth/oidc/callback
func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		redirectOIDCError(w, r, "Connexion SSO refusée ("+errParam+").")
		return
	}
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if state == "" || code == "" {
		redirectOIDCError(w, r, "Réponse SSO incomplète.")
		return
	}
	cookie, cErr := r.Cookie("fc_oidc_state")
	http.SetCookie(w, &http.Cookie{
		Name:     "fc_oidc_state",
		Value:    "",
		Path:     "/api/v1/auth/oidc",
		HttpOnly: true,
		Secure:   s.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	if cErr != nil || cookie.Value != state {
		redirectOIDCError(w, r, "État SSO invalide ou expiré.")
		return
	}

	oidcStateMu.Lock()
	pending, ok := oidcStates[state]
	delete(oidcStates, state)
	oidcStateMu.Unlock()
	if !ok || time.Now().After(pending.ExpiresAt) {
		redirectOIDCError(w, r, "Session SSO expirée, veuillez réessayer.")
		return
	}

	cfg := s.loadOIDCConfig(ctx)
	if !cfg.Enabled || cfg.IssuerURL == "" || cfg.ClientID == "" {
		redirectOIDCError(w, r, "SSO désactivé.")
		return
	}
	doc, err := fetchOIDCDiscovery(ctx, cfg.IssuerURL)
	if err != nil {
		redirectOIDCError(w, r, "Découverte SSO impossible.")
		return
	}

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {pending.Redirect},
		"client_id":     {cfg.ClientID},
		"code_verifier": {pending.Verifier},
	}
	if secret := s.decryptOIDCSecret(cfg); secret != "" {
		form.Set("client_secret", secret)
	}
	tReq, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		redirectOIDCError(w, r, "Erreur échange de jeton SSO.")
		return
	}
	tReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tReq.Header.Set("Accept", "application/json")
	client := newOIDCHTTPClient()
	tResp, err := client.Do(tReq)
	if err != nil {
		redirectOIDCError(w, r, "Échange de jeton SSO impossible.")
		return
	}
	var tokenRes struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(tResp.Body, 256*1024)).Decode(&tokenRes)
	_ = tResp.Body.Close()
	if tResp.StatusCode >= 300 || tokenRes.AccessToken == "" {
		redirectOIDCError(w, r, "Jeton SSO refusé par le fournisseur.")
		return
	}

	uReq, err := http.NewRequestWithContext(ctx, http.MethodGet, doc.UserinfoEndpoint, nil)
	if err != nil {
		redirectOIDCError(w, r, "Lecture profil SSO impossible.")
		return
	}
	uReq.Header.Set("Authorization", "Bearer "+tokenRes.AccessToken)
	uReq.Header.Set("Accept", "application/json")
	uResp, err := client.Do(uReq)
	if err != nil {
		redirectOIDCError(w, r, "Contact userinfo SSO impossible.")
		return
	}
	var userinfo struct {
		Sub               string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Nickname          string `json:"nickname"`
		Email             string `json:"email"`
		Name              string `json:"name"`
	}
	_ = json.NewDecoder(io.LimitReader(uResp.Body, 256*1024)).Decode(&userinfo)
	_ = uResp.Body.Close()
	if uResp.StatusCode >= 300 || userinfo.Sub == "" {
		redirectOIDCError(w, r, "Identité SSO invalide.")
		return
	}

	// Construit les candidats d'identifiant FlexyCloud (preferred_username, nickname, local-part email)
	candidates := []string{}
	addCand := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		if at := strings.IndexByte(raw, '@'); at > 0 {
			raw = raw[:at]
		}
		clean := strings.Trim(oidcCleanRe.ReplaceAllString(raw, "_"), "._-")
		if len(clean) >= 2 {
			if len(clean) > 32 {
				clean = clean[:32]
			}
			candidates = append(candidates, clean)
		}
	}
	addCand(userinfo.PreferredUsername)
	addCand(userinfo.Nickname)
	addCand(userinfo.Email)
	addCand(userinfo.Name)
	if len(candidates) == 0 {
		addCand("sso_" + userinfo.Sub)
	}

	// Liaison stricte par (auth_provider='oidc', external_subject=sub) :
	// ne jamais associer automatiquement une identité OIDC à un compte local existant
	// par simple correspondance de nom d'utilisateur (évite toute usurpation / contournement 2FA).
	var matched *db.User
	if existing, err := s.repo.GetUserByExternalSubject(ctx, "oidc", userinfo.Sub); err == nil {
		matched = &existing
	}

	if matched == nil {
		if !cfg.AutoCreateUsers {
			redirectOIDCError(w, r, "Aucun compte SSO associé à cet utilisateur. Demandez à l'administrateur d'activer le provisionnement automatique.")
			return
		}
		var chosenUsername string
		for _, cand := range candidates {
			if _, err := s.repo.GetUserByUsername(ctx, cand); errors.Is(err, db.ErrNotFound) {
				chosenUsername = cand
				break
			}
		}
		if chosenUsername == "" {
			base := candidates[0]
			if len(base) > 25 {
				base = base[:25]
			}
			for i := 0; i < 5; i++ {
				sfx, _ := randomB64URL(4)
				sfx = strings.ToLower(oidcCleanRe.ReplaceAllString(sfx, ""))
				if len(sfx) > 6 {
					sfx = sfx[:6]
				}
				cand := base + "_" + sfx
				if _, err := s.repo.GetUserByUsername(ctx, cand); errors.Is(err, db.ErrNotFound) {
					chosenUsername = cand
					break
				}
			}
		}
		if chosenUsername == "" {
			redirectOIDCError(w, r, "Impossible de déterminer un identifiant libre pour ce compte SSO.")
			return
		}
		randPass, _ := randomB64URL(32)
		hash, err := auth.HashPassword(randPass)
		if err != nil {
			redirectOIDCError(w, r, "Création de compte impossible.")
			return
		}
		sub := userinfo.Sub
		newUser := db.User{
			ID:              uuid.NewString(),
			Username:        chosenUsername,
			PasswordHash:    hash,
			AuthProvider:    "oidc",
			ExternalSubject: &sub,
			Role:            "user",
		}
		if err := s.repo.CreateUser(ctx, newUser); err != nil {
			redirectOIDCError(w, r, "Provisionnement du compte impossible.")
			return
		}
		matched = &newUser
	}

	tok, err := s.auth.StartSession(ctx, matched.ID, s.clientIP(r), r.UserAgent())
	if err != nil {
		redirectOIDCError(w, r, "Création de session impossible.")
		return
	}
	s.auth.SetSessionCookie(w, tok, s.isHTTPS(r))
	uid := matched.ID
	s.audit(r, &uid, matched.Username, "auth.oidc.login", cfg.ProviderName, true)
	http.Redirect(w, r, "/", http.StatusFound)
}

// GET /api/v1/admin/oidc
func (s *Server) handleAdminGetOIDC(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadOIDCConfig(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":         cfg.Enabled,
		"providerName":    cfg.ProviderName,
		"issuerUrl":       cfg.IssuerURL,
		"clientId":        cfg.ClientID,
		"hasClientSecret": cfg.ClientSecretEnc != "",
		"scopes":          cfg.Scopes,
		"autoCreateUsers": cfg.AutoCreateUsers,
		"callbackUrl":     s.oidcCallbackURL(r),
	})
}

// PATCH /api/v1/admin/oidc
func (s *Server) handleAdminUpdateOIDC(w http.ResponseWriter, r *http.Request) {
	cur := s.loadOIDCConfig(r.Context())
	var body struct {
		Enabled         *bool   `json:"enabled"`
		ProviderName    *string `json:"providerName"`
		IssuerURL       *string `json:"issuerUrl"`
		ClientID        *string `json:"clientId"`
		ClientSecret    *string `json:"clientSecret"`
		Scopes          *string `json:"scopes"`
		AutoCreateUsers *bool   `json:"autoCreateUsers"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if body.Enabled != nil {
		cur.Enabled = *body.Enabled
	}
	if body.ProviderName != nil {
		name := strings.TrimSpace(*body.ProviderName)
		if name == "" {
			name = "SSO"
		}
		if len(name) > 40 {
			name = name[:40]
		}
		cur.ProviderName = name
	}
	if body.IssuerURL != nil {
		iss := strings.TrimRight(strings.TrimSpace(*body.IssuerURL), "/")
		if iss != "" {
			u, err := url.Parse(iss)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "URL Issuer http(s) invalide"})
				return
			}
		}
		cur.IssuerURL = iss
	}
	if body.ClientID != nil {
		cur.ClientID = strings.TrimSpace(*body.ClientID)
	}
	if body.ClientSecret != nil {
		sec := strings.TrimSpace(*body.ClientSecret)
		if sec == "" {
			cur.ClientSecretEnc = ""
		} else if s.s3Secrets != nil {
			enc, err := s.s3Secrets.Encrypt("oidc:secret", sec)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement du secret OIDC impossible"})
				return
			}
			cur.ClientSecretEnc = enc
		}
	}
	if body.Scopes != nil {
		sc := strings.TrimSpace(*body.Scopes)
		if sc == "" {
			sc = "openid profile email"
		}
		cur.Scopes = sc
	}
	if body.AutoCreateUsers != nil {
		cur.AutoCreateUsers = *body.AutoCreateUsers
	}

	raw, _ := json.Marshal(cur)
	if err := s.repo.SetAppSetting(r.Context(), "oidc_config", string(raw)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement OIDC impossible"})
		return
	}
	actor := currentUser(r)
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.oidc.update", cur.ProviderName, true)
	s.handleAdminGetOIDC(w, r)
}

// POST /api/v1/admin/oidc/test
func (s *Server) handleAdminTestOIDC(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IssuerURL string `json:"issuerUrl"`
	}
	_ = readJSON(w, r, &body)
	iss := strings.TrimSpace(body.IssuerURL)
	if iss == "" {
		iss = s.loadOIDCConfig(r.Context()).IssuerURL
	}
	doc, err := fetchOIDCDiscovery(r.Context(), iss)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                    true,
		"issuer":                doc.Issuer,
		"authorizationEndpoint": doc.AuthorizationEndpoint,
		"tokenEndpoint":         doc.TokenEndpoint,
		"userinfoEndpoint":      doc.UserinfoEndpoint,
	})
}
