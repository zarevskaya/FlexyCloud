package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func (e *testEnv) uploadDropFile(t *testing.T, token, filename string, data []byte, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatalf("Write: %v", err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/public/drops/"+token+"/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func TestFileDropLifecycleAndSecurity(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, _ := setupAliceAndBob(t, env)

	// Alice crée un dossier cible "Depots"
	rec := env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "Depots"}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder = %d", rec.Code)
	}
	var folder struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &folder)

	// Alice crée un lien de dépôt protégé par mot de passe, max 2 fichiers
	rec = env.doJSON(t, http.MethodPost, "/api/v1/drops", map[string]any{
		"folderId": folder.ID,
		"title":    "Photos vacances",
		"password": "secret-drop",
		"maxFiles": 2,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create drop = %d (%s)", rec.Code, rec.Body.String())
	}
	var drop struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &drop)
	if drop.Token == "" {
		t.Fatalf("missing drop token")
	}

	// Sans déverrouillage -> info renvoie unlocked=false et upload renvoie 401
	info := env.doJSON(t, http.MethodGet, "/api/v1/public/drops/"+drop.Token, nil, nil, "")
	if info.Code != http.StatusOK {
		t.Fatalf("public info = %d", info.Code)
	}
	if up := env.uploadDropFile(t, drop.Token, "hello.txt", []byte("abc"), nil); up.Code != http.StatusUnauthorized {
		t.Fatalf("locked upload = %d, want 401", up.Code)
	}

	// Mauvais mot de passe -> 401
	bad := env.doJSON(t, http.MethodPost, "/api/v1/public/drops/"+drop.Token+"/unlock", map[string]any{"password": "wrong"}, nil, "")
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("bad unlock = %d, want 401", bad.Code)
	}

	// Bon mot de passe -> cookie
	okUnlock := env.doJSON(t, http.MethodPost, "/api/v1/public/drops/"+drop.Token+"/unlock", map[string]any{"password": "secret-drop"}, nil, "")
	if okUnlock.Code != http.StatusOK {
		t.Fatalf("unlock = %d (%s)", okUnlock.Code, okUnlock.Body.String())
	}
	dropCookies := okUnlock.Result().Cookies()

	// Upload #1 -> 201
	up1 := env.uploadDropFile(t, drop.Token, "photo.txt", []byte("payload-1"), dropCookies)
	if up1.Code != http.StatusCreated {
		t.Fatalf("upload 1 = %d (%s)", up1.Code, up1.Body.String())
	}
	// Upload #2 avec le même nom -> renommage anti-collision "photo (2).txt"
	up2 := env.uploadDropFile(t, drop.Token, "photo.txt", []byte("payload-2"), dropCookies)
	if up2.Code != http.StatusCreated {
		t.Fatalf("upload 2 = %d (%s)", up2.Code, up2.Body.String())
	}
	var res2 struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(up2.Body.Bytes(), &res2)
	if res2.Name != "photo (2).txt" {
		t.Fatalf("expected anti-collision name 'photo (2).txt', got %q", res2.Name)
	}

	// Upload #3 dépasse maxFiles=2 -> 410 Gone
	up3 := env.uploadDropFile(t, drop.Token, "extra.txt", []byte("payload-3"), dropCookies)
	if up3.Code != http.StatusGone {
		t.Fatalf("upload 3 = %d, want 410", up3.Code)
	}

	// Alice révoque le lien
	del := env.doJSON(t, http.MethodDelete, "/api/v1/drops/"+drop.ID, nil, aliceCookies, "http://example.local")
	if del.Code != http.StatusOK {
		t.Fatalf("delete drop = %d", del.Code)
	}
	if gone := env.doJSON(t, http.MethodGet, "/api/v1/public/drops/"+drop.Token, nil, nil, ""); gone.Code != http.StatusNotFound {
		t.Fatalf("after revoke = %d, want 404", gone.Code)
	}
}
