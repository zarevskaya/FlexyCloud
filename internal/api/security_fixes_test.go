package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestOIDCBlocksLocalAdminTakeoverAndUsesExternalSubject(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	origin := "http://example.local"

	// 1. Setup local admin account ("admin")
	rec := env.doJSON(t, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"code":     env.setupCode,
		"username": "admin",
		"password": "SuperSecretPass123!",
	}, nil, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body.String())
	}
	adminCookies := rec.Result().Cookies()

	// 2. Fake OIDC provider returning preferred_username="admin" (attempting local admin collision)
	var idpURL string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer":                 idpURL,
				"authorization_endpoint": idpURL + "/auth",
				"token_endpoint":         idpURL + "/token",
				"userinfo_endpoint":      idpURL + "/userinfo",
			})
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "tok-123",
			})
		case "/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"sub":                "oidc-sub-999",
				"preferred_username": "admin",
				"email":              "admin@evil.example",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()
	idpURL = idp.URL

	// 3. Configure OIDC with autoCreateUsers=false
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/oidc", map[string]any{
		"enabled":         true,
		"providerName":    "TestIdP",
		"issuerUrl":       idpURL,
		"clientId":        "client-1",
		"autoCreateUsers": false,
	}, adminCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("configure oidc = %d: %s", rec.Code, rec.Body.String())
	}

	doOIDCFlow := func() *httptest.ResponseRecorder {
		loginReq := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/auth/oidc/login", nil)
		loginRec := httptest.NewRecorder()
		env.srv.ServeHTTP(loginRec, loginReq)
		if loginRec.Code != http.StatusFound {
			t.Fatalf("oidc login = %d: %s", loginRec.Code, loginRec.Body.String())
		}
		loc, err := url.Parse(loginRec.Header().Get("Location"))
		if err != nil {
			t.Fatalf("parse redirect: %v", err)
		}
		state := loc.Query().Get("state")
		if state == "" {
			t.Fatalf("missing state in redirect %q", loc.String())
		}
		cbReq := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/auth/oidc/callback?code=abc&state="+url.QueryEscape(state), nil)
		for _, c := range loginRec.Result().Cookies() {
			cbReq.AddCookie(c)
		}
		cbRec := httptest.NewRecorder()
		env.srv.ServeHTTP(cbRec, cbReq)
		return cbRec
	}

	// With autoCreateUsers=false, OIDC user MUST NOT take over local "admin" account
	cbRec := doOIDCFlow()
	if cbRec.Code != http.StatusFound {
		t.Fatalf("callback = %d", cbRec.Code)
	}
	if !strings.Contains(cbRec.Header().Get("Location"), "oidc_error=") {
		t.Fatalf("expected oidc_error when autoCreateUsers=false and local admin has same username, got %q", cbRec.Header().Get("Location"))
	}

	// 4. Enable autoCreateUsers=true: must provision a separate role="user" OIDC account (NOT local admin)
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/oidc", map[string]any{
		"autoCreateUsers": true,
	}, adminCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable autoCreateUsers = %d", rec.Code)
	}

	cbRec = doOIDCFlow()
	if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "/" {
		t.Fatalf("expected redirect to /, got %d %q", cbRec.Code, cbRec.Header().Get("Location"))
	}
	oidcCookies := cbRec.Result().Cookies()

	meReq := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/auth/me", nil)
	for _, c := range oidcCookies {
		meReq.AddCookie(c)
	}
	meRec := httptest.NewRecorder()
	env.srv.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("me = %d: %s", meRec.Code, meRec.Body.String())
	}
	var meResp struct {
		User struct {
			ID           string `json:"id"`
			Username     string `json:"username"`
			Role         string `json:"role"`
			AuthProvider string `json:"authProvider"`
		} `json:"user"`
	}
	if err := json.Unmarshal(meRec.Body.Bytes(), &meResp); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	me := meResp.User
	if me.Role != "user" || me.AuthProvider != "oidc" || me.Username == "admin" {
		t.Fatalf("unexpected provisioned OIDC user (possible local admin takeover): %+v", me)
	}

	// 5. Second OIDC login with same sub must return the exact same OIDC user ID
	cbRec2 := doOIDCFlow()
	meReq2 := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/auth/me", nil)
	for _, c := range cbRec2.Result().Cookies() {
		meReq2.AddCookie(c)
	}
	meRec2 := httptest.NewRecorder()
	env.srv.ServeHTTP(meRec2, meReq2)
	var meResp2 struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(meRec2.Body.Bytes(), &meResp2)
	if meResp2.User.ID != me.ID {
		t.Fatalf("expected stable OIDC user %s on relogin, got %s", me.ID, meResp2.User.ID)
	}
}

func TestPhotosListStrictUserIsolation(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)

	// Minimal valid PNG header
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	if rec := env.uploadFile(t, "alice.png", pngBytes, "", aliceCookies); rec.Code != http.StatusCreated {
		t.Fatalf("upload alice.png = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := env.uploadFile(t, "bob.png", pngBytes, "", bobCookies); rec.Code != http.StatusCreated {
		t.Fatalf("upload bob.png = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := env.uploadFile(t, "note.txt", []byte("hello"), "", aliceCookies); rec.Code != http.StatusCreated {
		t.Fatalf("upload note.txt = %d: %s", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/photos?kind=image", nil)
	for _, c := range aliceCookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("photos alice = %d: %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Total int `json:"total"`
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode photos: %v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 || res.Items[0].Name != "alice.png" {
		t.Fatalf("expected only alice.png, got %+v", res)
	}

	// kind=video must return 0 items for alice
	reqVid := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/photos?kind=video", nil)
	for _, c := range aliceCookies {
		reqVid.AddCookie(c)
	}
	recVid := httptest.NewRecorder()
	env.srv.ServeHTTP(recVid, reqVid)
	var resVid struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(recVid.Body.Bytes(), &resVid)
	if resVid.Total != 0 {
		t.Fatalf("expected 0 videos, got %d", resVid.Total)
	}
}
