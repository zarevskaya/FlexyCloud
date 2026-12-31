package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInternalUserSharesSecurityAndFlow(t *testing.T) {
	env := newTestEnv(t, 2<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)
	origin := "http://example.local"

	// 1. Annuaire minimal : Alice voit Bob (mais pas elle-même)
	rec := env.doJSON(t, http.MethodGet, "/api/v1/users/directory", nil, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("directory: expected 200, got %d", rec.Code)
	}
	var dir struct {
		Users []struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"users"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&dir)
	if len(dir.Users) != 1 || dir.Users[0].Username != "bob" {
		t.Fatalf("unexpected directory: %+v", dir.Users)
	}
	bobID := dir.Users[0].ID

	// 2. Alice crée un dossier partagé + un dossier privé (non partagé) avec un fichier dans chaque
	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "ProjetCommun"}, aliceCookies, origin)
	var sharedFolder struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&sharedFolder)

	rec = env.doJSON(t, http.MethodPost, "/api/v1/folders", map[string]any{"name": "SecretAlice"}, aliceCookies, origin)
	var secretFolder struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&secretFolder)

	upShared := env.uploadFile(t, "spec.txt", []byte("contenu partage"), sharedFolder.ID, aliceCookies)
	if upShared.Code != http.StatusCreated {
		t.Fatalf("upload shared = %d", upShared.Code)
	}
	var sharedFile struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(upShared.Body).Decode(&sharedFile)

	upSecret := env.uploadFile(t, "secret.txt", []byte("top secret"), secretFolder.ID, aliceCookies)
	if upSecret.Code != http.StatusCreated {
		t.Fatalf("upload secret = %d", upSecret.Code)
	}
	var secretFile struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(upSecret.Body).Decode(&secretFile)

	// 3. Alice partage ProjetCommun à Bob en lecture seule
	rec = env.doJSON(t, http.MethodPost, "/api/v1/user-shares", map[string]any{
		"kind":        "folder",
		"id":          sharedFolder.ID,
		"recipientId": bobID,
		"permission":  "read",
	}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user share: expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var share struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&share)

	// 4. Bob voit le partage dans /shared-with-me et peut lister ProjetCommun
	rec = env.doJSON(t, http.MethodGet, "/api/v1/shared-with-me", nil, bobCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("shared-with-me: expected 200, got %d", rec.Code)
	}
	var swm struct {
		Shares []struct {
			ID         string `json:"id"`
			ItemName   string `json:"itemName"`
			Permission string `json:"permission"`
		} `json:"shares"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&swm)
	if len(swm.Shares) != 1 || swm.Shares[0].ItemName != "ProjetCommun" || swm.Shares[0].Permission != "read" {
		t.Fatalf("unexpected shared-with-me: %+v", swm.Shares)
	}

	rec = env.doJSON(t, http.MethodGet, "/api/v1/shared-with-me/"+share.ID+"/list", nil, bobCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("list shared folder: expected 200, got %d", rec.Code)
	}

	// 5. Sécurité : Bob ne peut PAS lister le dossier secret d'Alice via ?folder_id=...
	rec = env.doJSON(t, http.MethodGet, "/api/v1/shared-with-me/"+share.ID+"/list?folder_id="+secretFolder.ID, nil, bobCookies, origin)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for out-of-tree folder_id, got %d", rec.Code)
	}

	// 6. Sécurité : Bob peut télécharger spec.txt mais PAS secret.txt
	rec = env.doJSON(t, http.MethodGet, "/api/v1/shared-with-me/"+share.ID+"/download?file_id="+sharedFile.ID, nil, bobCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 downloading shared file, got %d", rec.Code)
	}
	if rec.Body.String() != "contenu partage" {
		t.Fatalf("unexpected content: %q", rec.Body.String())
	}

	rec = env.doJSON(t, http.MethodGet, "/api/v1/shared-with-me/"+share.ID+"/download?file_id="+secretFile.ID, nil, bobCookies, origin)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 downloading out-of-tree file, got %d", rec.Code)
	}

	// 7. Helper d'upload multipart pour Bob
	uploadAsBob := func(filename, content string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write([]byte(content))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "http://example.local/api/v1/shared-with-me/"+share.ID+"/upload", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Origin", origin)
		for _, c := range bobCookies {
			req.AddCookie(c)
		}
		rr := httptest.NewRecorder()
		env.srv.ServeHTTP(rr, req)
		return rr
	}

	// En lecture seule, l'upload de Bob doit être refusé (403)
	rec = uploadAsBob("contrib.txt", "hello")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on read-only share upload, got %d", rec.Code)
	}

	// 8. Alice passe le partage en lecture/écriture → Bob peut déposer un fichier
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/user-shares/"+share.ID, map[string]any{"permission": "write"}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch share permission: expected 200, got %d", rec.Code)
	}

	rec = uploadAsBob("contrib.txt", "hello from bob")
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on write share upload, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 9. Alice révoque le partage → Bob perd immédiatement l'accès
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/user-shares/"+share.ID, nil, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete user share: expected 200, got %d", rec.Code)
	}

	rec = env.doJSON(t, http.MethodGet, "/api/v1/shared-with-me/"+share.ID+"/list", nil, bobCookies, origin)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after revoke, got %d", rec.Code)
	}
}
