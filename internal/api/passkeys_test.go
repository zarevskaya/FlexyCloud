package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestPasskeysEndpointsAndSecurity(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)
	origin := "http://example.local"

	// 1. /auth/status expose passkeysAvailable=false initialement
	rec := env.doJSON(t, http.MethodGet, "/api/v1/auth/status", nil, nil, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("auth/status = %d", rec.Code)
	}
	var st struct {
		PasskeysAvailable bool `json:"passkeysAvailable"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&st)
	if st.PasskeysAvailable {
		t.Fatalf("expected passkeysAvailable=false initially")
	}

	// 2. Liste des passkeys requiert l'auth
	rec = env.doJSON(t, http.MethodGet, "/api/v1/account/passkeys", nil, nil, origin)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauth, got %d", rec.Code)
	}

	// 3. Alice peut lister ses passkeys (vide) et démarrer un enregistrement WebAuthn
	rec = env.doJSON(t, http.MethodGet, "/api/v1/account/passkeys", nil, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("list passkeys = %d", rec.Code)
	}

	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/passkeys/register/begin", map[string]any{}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("register/begin = %d (%s)", rec.Code, rec.Body.String())
	}
	var regBegin struct {
		SessionID string `json:"sessionId"`
		Options   struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
				RP        struct {
					ID string `json:"id"`
				} `json:"rp"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&regBegin)
	if regBegin.SessionID == "" || regBegin.Options.PublicKey.Challenge == "" {
		t.Fatalf("expected valid sessionId and challenge, got %+v", regBegin)
	}

	// 4. Un finish avec une réponse invalide est refusé et consomme la session (usage unique)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/passkeys/register/finish", map[string]any{
		"sessionId":  regBegin.SessionID,
		"name":       "MacBook",
		"credential": map[string]any{"id": "bad"},
	}, aliceCookies, origin)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid credential, got %d", rec.Code)
	}

	// Réutilisation de la même sessionId → refusée
	rec = env.doJSON(t, http.MethodPost, "/api/v1/account/passkeys/register/finish", map[string]any{
		"sessionId":  regBegin.SessionID,
		"name":       "MacBook",
		"credential": map[string]any{"id": "bad"},
	}, aliceCookies, origin)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on replayed sessionId, got %d", rec.Code)
	}

	// 5. Login discoverable begin retourne challenge + sessionId
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/passkey/login/begin", map[string]any{}, nil, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("login/begin = %d (%s)", rec.Code, rec.Body.String())
	}
	var loginBegin struct {
		SessionID string `json:"sessionId"`
		Options   struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&loginBegin)
	if loginBegin.SessionID == "" || loginBegin.Options.PublicKey.Challenge == "" {
		t.Fatalf("expected valid login sessionId and challenge")
	}

	// 6. Login finish avec payload invalide → 400
	rec = env.doJSON(t, http.MethodPost, "/api/v1/auth/passkey/login/finish", map[string]any{
		"sessionId":  loginBegin.SessionID,
		"credential": map[string]any{"id": "invalid"},
	}, nil, origin)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid login credential, got %d", rec.Code)
	}
}
