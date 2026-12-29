package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func startTestMockS3(t *testing.T, bucket, accessKey string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	objs := map[string]struct {
		data []byte
		ct   string
		mod  time.Time
	}{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential="+accessKey+"/") {
			http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
			return
		}
		trimmed := strings.TrimPrefix(r.URL.Path, "/")
		parts := strings.SplitN(trimmed, "/", 2)
		if len(parts) == 0 || parts[0] != bucket {
			http.Error(w, "<Error><Code>NoSuchBucket</Code></Error>", http.StatusNotFound)
			return
		}
		key := ""
		if len(parts) == 2 {
			key = parts[1]
		}
		mu.Lock()
		defer mu.Unlock()

		if r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
			prefix := r.URL.Query().Get("prefix")
			delim := r.URL.Query().Get("delimiter")
			type content struct {
				Key          string `xml:"Key"`
				LastModified string `xml:"LastModified"`
				ETag         string `xml:"ETag"`
				Size         int64  `xml:"Size"`
			}
			type commonPref struct {
				Prefix string `xml:"Prefix"`
			}
			var res struct {
				XMLName        xml.Name     `xml:"ListBucketResult"`
				Contents       []content    `xml:"Contents"`
				CommonPrefixes []commonPref `xml:"CommonPrefixes"`
			}
			seen := map[string]bool{}
			var keys []string
			for k := range objs {
				if strings.HasPrefix(k, prefix) {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			for _, k := range keys {
				rest := strings.TrimPrefix(k, prefix)
				if delim != "" {
					if idx := strings.Index(rest, delim); idx >= 0 {
						cp := prefix + rest[:idx+len(delim)]
						if !seen[cp] {
							seen[cp] = true
							res.CommonPrefixes = append(res.CommonPrefixes, commonPref{Prefix: cp})
						}
						continue
					}
				}
				o := objs[k]
				res.Contents = append(res.Contents, content{
					Key:          k,
					LastModified: o.mod.UTC().Format(time.RFC3339),
					ETag:         `"etag-1"`,
					Size:         int64(len(o.data)),
				})
			}
			w.Header().Set("Content-Type", "application/xml")
			_ = xml.NewEncoder(w).Encode(res)
			return
		}

		switch r.Method {
		case http.MethodPut:
			if copySrc := r.Header.Get("X-Amz-Copy-Source"); copySrc != "" {
				dec, _ := url.PathUnescape(strings.TrimPrefix(copySrc, "/"))
				sp := strings.SplitN(dec, "/", 2)
				if len(sp) != 2 {
					http.NotFound(w, r)
					return
				}
				orig, ok := objs[sp[1]]
				if !ok {
					http.NotFound(w, r)
					return
				}
				cp := append([]byte(nil), orig.data...)
				objs[key] = struct {
					data []byte
					ct   string
					mod  time.Time
				}{data: cp, ct: orig.ct, mod: time.Now().UTC()}
				w.WriteHeader(http.StatusOK)
				return
			}
			b, _ := io.ReadAll(r.Body)
			objs[key] = struct {
				data []byte
				ct   string
				mod  time.Time
			}{data: b, ct: r.Header.Get("Content-Type"), mod: time.Now().UTC()}
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			o, ok := objs[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			if o.ct != "" {
				w.Header().Set("Content-Type", o.ct)
			}
			http.ServeContent(w, r, key, o.mod, bytes.NewReader(o.data))
		case http.MethodDelete:
			delete(objs, key)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
}

func TestS3MountsVisibilityReadOnlyAndFullCRUD(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)
	bobUser, err := env.repo.GetUserByUsername(context.Background(), "bob")
	if err != nil {
		t.Fatalf("get bob: %v", err)
	}

	s3Srv := startTestMockS3(t, "rustfs", "KEY1")
	defer s3Srv.Close()

	// 1. Bob (non-admin) ne peut pas gérer les montages S3 → 403
	rec := env.doJSON(t, http.MethodPost, "/api/v1/admin/mounts", map[string]any{
		"name": "Evil", "endpoint": s3Srv.URL, "bucket": "rustfs", "accessKey": "KEY1", "secretKey": "SEC1",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create mount par bob: attendu 403, reçu %d", rec.Code)
	}

	// 1b. Par défaut sur une installation neuve, S3 est désactivé (coupe-circuit réseau sortant → 403)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/mounts/test", map[string]any{
		"endpoint": s3Srv.URL, "bucket": "rustfs", "accessKey": "KEY1", "secretKey": "SEC1", "pathStyle": true,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("test mount S3 alors que désactivé: attendu 403, reçu %d", rec.Code)
	}

	// Alice (admin) active le module S3 global
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/s3", map[string]bool{
		"enabled": true,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("activation globale S3: attendu 200, reçu %d", rec.Code)
	}

	// 2. Test de connexion S3 par Alice (admin)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/mounts/test", map[string]any{
		"endpoint": s3Srv.URL, "bucket": "rustfs", "accessKey": "KEY1", "secretKey": "SEC1", "pathStyle": true,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("test mount S3: attendu 200, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Alice crée 3 montages : privé, pour Bob (lecture seule), et pour tous (lecture/écriture)
	createMount := func(payload map[string]any) string {
		t.Helper()
		r := env.doJSON(t, http.MethodPost, "/api/v1/admin/mounts", payload, aliceCookies, "http://example.local")
		if r.Code != http.StatusCreated {
			t.Fatalf("create mount: %d (%s)", r.Code, r.Body.String())
		}
		if strings.Contains(r.Body.String(), "SEC1") {
			t.Fatalf("la secretKey ne doit jamais être renvoyée en JSON")
		}
		var out struct{ ID string }
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		return out.ID
	}

	privID := createMount(map[string]any{
		"name": "Admin Privé", "endpoint": s3Srv.URL, "bucket": "rustfs", "accessKey": "KEY1", "secretKey": "SEC1",
		"pathStyle": true, "visibility": "private",
	})
	bobRoID := createMount(map[string]any{
		"name": "Archives Bob", "endpoint": s3Srv.URL, "bucket": "rustfs", "accessKey": "KEY1", "secretKey": "SEC1",
		"pathStyle": true, "readOnly": true, "visibility": "user", "targetUserId": bobUser.ID,
	})
	allRwID := createMount(map[string]any{
		"name": "Partagé RustFS", "endpoint": s3Srv.URL, "bucket": "rustfs", "accessKey": "KEY1", "secretKey": "SEC1",
		"pathStyle": true, "readOnly": false, "visibility": "all",
	})

	// 4. Bob ne voit que 2 montages (bobRoID + allRwID) et PAS privID
	req := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/mounts", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var bobMounts struct {
		Mounts []struct {
			ID       string `json:"id"`
			Endpoint string `json:"endpoint"`
		} `json:"mounts"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobMounts)
	if len(bobMounts.Mounts) != 2 {
		t.Fatalf("bob devrait voir 2 montages, reçu %d (%s)", len(bobMounts.Mounts), rec.Body.String())
	}
	for _, m := range bobMounts.Mounts {
		if m.ID == privID {
			t.Fatalf("bob ne doit jamais voir le montage privé")
		}
		if m.Endpoint != "" {
			t.Fatalf("endpoint ne doit pas être exposé dans /api/v1/mounts")
		}
	}

	// Bob essaie d'accéder directement au montage privé → 404
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/mounts/"+privID+"/list", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("accès montage privé par bob: attendu 404, reçu %d", rec.Code)
	}

	// 5. Bob essaie d'écrire sur son montage lecture seule → 403
	rec = env.doJSON(t, http.MethodPost, "/api/v1/mounts/"+bobRoID+"/folder", map[string]string{
		"prefix": "", "name": "Interdit",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("écriture sur montage lecture seule: attendu 403, reçu %d", rec.Code)
	}

	// 6. Bob travaille sur le montage partagé lecture/écriture (allRwID)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/mounts/"+allRwID+"/folder", map[string]string{
		"prefix": "", "name": "Docs",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusCreated {
		t.Fatalf("mkdir S3: attendu 201, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	// Upload multipart d'un fichier HTML (vérifie ensuite que l'aperçu inline le bloque en 415 !)
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, _ := mw.CreateFormFile("file", "xss.html")
	_, _ = fw.Write([]byte("<script>alert(1)</script>"))
	_ = mw.Close()
	req = httptest.NewRequest(http.MethodPost, "http://example.local/api/v1/mounts/"+allRwID+"/upload?prefix=Docs/", &mp)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", "http://example.local")
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload S3: attendu 201, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	// Aperçu inline de xss.html doit être bloqué en 415
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/mounts/"+allRwID+"/preview?key=Docs/xss.html", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("aperçu HTML sur S3: attendu 415, reçu %d", rec.Code)
	}

	// Création / édition d'une note Markdown directement sur S3
	rec = env.doJSON(t, http.MethodPut, "/api/v1/mounts/"+allRwID+"/text", map[string]string{
		"prefix": "Docs/", "name": "memo", "content": "# Note S3\nOK",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("put text S3: attendu 200, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	// Aperçu de Docs/memo.md → 200 text/plain
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/mounts/"+allRwID+"/preview?key=Docs/memo.md", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "# Note S3\nOK" {
		t.Fatalf("preview memo.md: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Renommage
	rec = env.doJSON(t, http.MethodPost, "/api/v1/mounts/"+allRwID+"/rename", map[string]string{
		"key": "Docs/memo.md", "newName": "final.md",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("rename S3: attendu 200, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	// Suppression du dossier entier
	req = httptest.NewRequest(http.MethodDelete, "http://example.local/api/v1/mounts/"+allRwID+"/object?key=Docs/&isDir=1", nil)
	req.Header.Set("Origin", "http://example.local")
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete dir S3: attendu 200, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	// 7. Mise en pause d'un montage précis (allRwID) → Bob ne peut plus y accéder (404) mais voit encore bobRoID
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/mounts/"+allRwID+"/toggle", map[string]bool{
		"enabled": false,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("pause montage S3: attendu 200, reçu %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/mounts/"+allRwID+"/list", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("accès montage S3 en pause: attendu 404, reçu %d", rec.Code)
	}

	// 8. Désactivation globale S3 → coupe tous les montages immédiatement (404 + liste vide)
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/s3", map[string]bool{
		"enabled": false,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("désactivation globale S3: attendu 200, reçu %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/mounts/"+bobRoID+"/list", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("accès S3 après désactivation globale: attendu 404, reçu %d", rec.Code)
	}
}
