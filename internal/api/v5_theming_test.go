package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func (e *testEnv) uploadWallpaper(t *testing.T, path, filename string, data []byte, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "http://example.local"+path, &buf)
	req.RemoteAddr = "127.0.0.1:42424"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", "http://example.local")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func TestV5ThemingPreferencesWallpaperAndBranding(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// 1. Préférences par défaut + mise à jour + normalisation valeurs invalides
	rec := env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
		"theme":       "midnight",
		"accent":      "violet",
		"folderColor": "amber",
		"density":     "compact",
		"defaultView": "grid",
		"startTab":    "shares",
		"background":  "cosmos",
		"animation":   "starfield",
		"cardOpacity": 75,
		"bgBlur":      10,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("patch prefs = %d (%s)", rec.Code, rec.Body.String())
	}
	var prefs struct {
		Theme        string `json:"theme"`
		Accent       string `json:"accent"`
		FolderColor  string `json:"folderColor"`
		Density      string `json:"density"`
		CardOpacity  int    `json:"cardOpacity"`
		HasWallpaper bool   `json:"hasWallpaper"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prefs)
	if prefs.Theme != "midnight" || prefs.Accent != "violet" || prefs.FolderColor != "amber" || prefs.Density != "compact" || prefs.CardOpacity != 75 {
		t.Fatalf("unexpected prefs: %+v", prefs)
	}

	// Couleur personnalisée par dossier (création + modification + rejet valeur invalide)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{
		"name":  "Factures",
		"color": "emerald",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create colored folder = %d (%s)", rec.Code, rec.Body.String())
	}
	var fCol struct {
		ID    string  `json:"id"`
		Color *string `json:"color"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &fCol)
	if fCol.Color == nil || *fCol.Color != "emerald" {
		t.Fatalf("expected folder color emerald, got %+v", fCol)
	}
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/folders/"+fCol.ID, map[string]any{
		"color": "rose",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("patch folder color = %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &fCol)
	if fCol.Color == nil || *fCol.Color != "rose" {
		t.Fatalf("expected updated folder color rose, got %+v", fCol)
	}
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/folders/"+fCol.ID, map[string]any{
		"color": "invalid-color",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid folder color = %d, want 400", rec.Code)
	}

	// Valeurs hors bornes / inconnues ramenées aux bornes sûres
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
		"theme":       "xss-invalid",
		"cardOpacity": 5,
		"bgBlur":      999,
	}, aliceCookies, "http://example.local")
	_ = json.Unmarshal(rec.Body.Bytes(), &prefs)
	if prefs.Theme != "dark" || prefs.CardOpacity != 40 {
		t.Fatalf("clamping failed: %+v", prefs)
	}

	// 2. Fond d'écran utilisateur : rejette SVG (415), accepte PNG (200), puis suppression (200)
	rec = env.uploadWallpaper(t, "/api/v1/account/wallpaper", "evil.svg", []byte(`<svg onload="alert(1)"/>`), aliceCookies)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("svg wallpaper = %d, want 415", rec.Code)
	}

	pngBytes := makeTestPNG(t, 320, 200)
	rec = env.uploadWallpaper(t, "/api/v1/account/wallpaper", "bg.png", pngBytes, aliceCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("png wallpaper = %d (%s)", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prefs)
	if !prefs.HasWallpaper {
		t.Fatalf("expected hasWallpaper=true")
	}

	// Alice peut lire son fond d'écran, Bob (qui n'en a pas) reçoit 404 (isolation par compte)
	if r := env.doJSON(t, http.MethodGet, "/api/v1/account/wallpaper", nil, aliceCookies, ""); r.Code != http.StatusOK {
		t.Fatalf("alice get wallpaper = %d, want 200", r.Code)
	}
	if r := env.doJSON(t, http.MethodGet, "/api/v1/account/wallpaper", nil, bobCookies, ""); r.Code != http.StatusNotFound {
		t.Fatalf("bob get wallpaper = %d, want 404", r.Code)
	}
	if r := env.doJSON(t, http.MethodDelete, "/api/v1/account/wallpaper", nil, aliceCookies, "http://example.local"); r.Code != http.StatusOK {
		t.Fatalf("delete wallpaper = %d", r.Code)
	}

	// 3. Branding global : refusé à Bob (403), accepté à Alice (admin), lisible publiquement sans auth
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/branding", map[string]any{
		"appName": "HackCloud",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin branding = %d, want 403", rec.Code)
	}

	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/branding", map[string]any{
		"appName":         "Nuage Famille",
		"subtitle":        "Serveur maison",
		"loginOpacity":    55,
		"loginBlur":       12,
		"loginBackground": "cosmos",
		"loginAnimation":  "meteor",
		"loginAccent":     "violet",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin branding = %d (%s)", rec.Code, rec.Body.String())
	}

	// Upload fond de connexion
	rec = env.uploadWallpaper(t, "/api/v1/admin/branding/wallpaper", "login.png", pngBytes, aliceCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("login wallpaper upload = %d (%s)", rec.Code, rec.Body.String())
	}

	// Lecture publique sans cookie
	rec = env.doJSON(t, http.MethodGet, "/api/v1/branding", nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("public branding = %d", rec.Code)
	}
	var br struct {
		AppName        string `json:"appName"`
		LoginOpacity   int    `json:"loginOpacity"`
		LoginAnimation string `json:"loginAnimation"`
		LoginAccent    string `json:"loginAccent"`
		HasLoginBg     bool   `json:"hasLoginBg"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &br)
	if br.AppName != "Nuage Famille" || br.LoginOpacity != 55 || br.LoginAnimation != "meteor" || br.LoginAccent != "violet" || !br.HasLoginBg {
		t.Fatalf("unexpected public branding: %+v", br)
	}
	if r := env.doJSON(t, http.MethodGet, "/api/v1/branding/wallpaper", nil, nil, ""); r.Code != http.StatusOK {
		t.Fatalf("public login wallpaper = %d, want 200", r.Code)
	}
}

func TestV5UnifiedCustomizationParity(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)

	// 1. Accents (dont auto + coral) + thèmes complets + assombrissement du fond (0..80)
	for _, acc := range []string{"auto", "sky", "violet", "emerald", "cyan", "indigo", "amber", "coral", "rose", "slate"} {
		rec := env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
			"accent": acc,
		}, aliceCookies, "http://example.local")
		if rec.Code != http.StatusOK {
			t.Fatalf("accent %s = %d", acc, rec.Code)
		}
		var p struct {
			Accent string `json:"accent"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if p.Accent != acc {
			t.Fatalf("expected accent %s, got %s", acc, p.Accent)
		}
	}

	for _, amb := range []string{"graphite", "nuit", "moka", "noir", "catppuccin", "gruvbox", "nord", "tokyo", "dracula", "rose-pine", "forest"} {
		rec := env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
			"ambiance": amb,
			"bgDim":    25,
		}, aliceCookies, "http://example.local")
		if rec.Code != http.StatusOK {
			t.Fatalf("ambiance %s = %d", amb, rec.Code)
		}
		var p struct {
			Ambiance string `json:"ambiance"`
			BgDim    int    `json:"bgDim"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if p.Ambiance != amb || p.BgDim != 25 {
			t.Fatalf("unexpected ambiance/bgDim: %+v", p)
		}
	}

	// Valeurs hors bornes ramenées proprement
	rec := env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
		"ambiance": "invalid",
		"bgDim":    150,
	}, aliceCookies, "http://example.local")
	var clamped struct {
		Ambiance string `json:"ambiance"`
		BgDim    int    `json:"bgDim"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &clamped)
	if clamped.Ambiance != "graphite" || clamped.BgDim != 80 {
		t.Fatalf("expected ambiance=graphite, bgDim=80, got %+v", clamped)
	}

	// 2. Branding connexion : loginDim (0..80), loginGlow (bool), loginOpacity (0..100), accents indigo/slate
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/branding", map[string]any{
		"loginOpacity": 0,
		"loginDim":     65,
		"loginGlow":    false,
		"loginAccent":  "indigo",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("branding update = %d (%s)", rec.Code, rec.Body.String())
	}
	var br struct {
		LoginOpacity int    `json:"loginOpacity"`
		LoginDim     int    `json:"loginDim"`
		LoginGlow    bool   `json:"loginGlow"`
		LoginAccent  string `json:"loginAccent"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &br)
	if br.LoginOpacity != 0 || br.LoginDim != 65 || br.LoginGlow != false || br.LoginAccent != "indigo" {
		t.Fatalf("unexpected branding: %+v", br)
	}

	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/branding", map[string]any{
		"loginDim":    999,
		"loginGlow":   true,
		"loginAccent": "slate",
	}, aliceCookies, "http://example.local")
	_ = json.Unmarshal(rec.Body.Bytes(), &br)
	if br.LoginDim != 80 || br.LoginGlow != true || br.LoginAccent != "slate" {
		t.Fatalf("unexpected branding clamping/toggle: %+v", br)
	}

	// 3. Barres de progression unifiées (6 effets) + halos interface (uiGlow)
	for _, fx := range []string{"aucun", "shimmer", "pulse", "rayures", "flux", "neon"} {
		rec := env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
			"progress": fx,
			"uiGlow":   false,
		}, aliceCookies, "http://example.local")
		if rec.Code != http.StatusOK {
			t.Fatalf("progress %s = %d", fx, rec.Code)
		}
		var p struct {
			Progress string `json:"progress"`
			UiGlow   bool   `json:"uiGlow"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if p.Progress != fx || p.UiGlow != false {
			t.Fatalf("unexpected progress/uiGlow: %+v", p)
		}
	}
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/account/preferences", map[string]any{
		"progress": "invalid-fx",
		"uiGlow":   true,
	}, aliceCookies, "http://example.local")
	var clampedFx struct {
		Progress string `json:"progress"`
		UiGlow   bool   `json:"uiGlow"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &clampedFx)
	if clampedFx.Progress != "shimmer" || clampedFx.UiGlow != true {
		t.Fatalf("expected progress=shimmer, uiGlow=true, got %+v", clampedFx)
	}
}
