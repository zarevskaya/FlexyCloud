package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeWebDAVRemote simule un serveur WebDAV distant minimal pour tester les handlers API de bout en bout.
type fakeWebDAVRemote struct {
	mu    sync.Mutex
	user  string
	pass  string
	dirs  map[string]time.Time
	files map[string][]byte
}

func newFakeWebDAVRemote(user, pass string) *fakeWebDAVRemote {
	return &fakeWebDAVRemote{
		user:  user,
		pass:  pass,
		dirs:  map[string]time.Time{"": time.Now().UTC()},
		files: map[string][]byte{},
	}
}

func (f *fakeWebDAVRemote) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u, p, ok := r.BasicAuth()
	if !ok || u != f.user || p != f.pass {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	rel := strings.Trim(r.URL.Path, "/")
	f.mu.Lock()
	defer f.mu.Unlock()

	switch r.Method {
	case "PROPFIND":
		_, isDir := f.dirs[rel]
		data, isFile := f.files[rel]
		if !isDir && !isFile {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
		add := func(item string, dir bool, size int) {
			href := "/"
			if item != "" {
				segs := strings.Split(item, "/")
				for i, s := range segs {
					segs[i] = url.PathEscape(s)
				}
				href = "/" + strings.Join(segs, "/")
			}
			if dir && !strings.HasSuffix(href, "/") {
				href += "/"
			}
			var esc bytes.Buffer
			_ = xml.EscapeText(&esc, []byte(href))
			b.WriteString("<D:response><D:href>" + esc.String() + "</D:href><D:propstat><D:prop>")
			if dir {
				b.WriteString("<D:resourcetype><D:collection/></D:resourcetype>")
			} else {
				fmt.Fprintf(&b, "<D:resourcetype/><D:getcontentlength>%d</D:getcontentlength>", size)
			}
			b.WriteString("<D:getlastmodified>" + time.Now().UTC().Format(http.TimeFormat) + "</D:getlastmodified>")
			b.WriteString("</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>")
		}
		if isDir {
			add(rel, true, 0)
			if r.Header.Get("Depth") == "1" {
				for k := range f.dirs {
					if k != "" && k != rel && davParent(k) == rel {
						add(k, true, 0)
					}
				}
				for k, v := range f.files {
					if davParent(k) == rel {
						add(k, false, len(v))
					}
				}
			}
		} else {
			add(rel, false, len(data))
		}
		b.WriteString("</D:multistatus>")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, b.String())

	case "MKCOL":
		f.dirs[rel] = time.Now().UTC()
		w.WriteHeader(http.StatusCreated)

	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		f.files[rel] = body
		w.WriteHeader(http.StatusCreated)

	case http.MethodGet:
		data, ok := f.files[rel]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		http.ServeContent(w, r, path.Base(rel), time.Now(), bytes.NewReader(data))

	case "MOVE":
		du, err := url.Parse(r.Header.Get("Destination"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		dst := strings.Trim(du.Path, "/")
		if data, ok := f.files[rel]; ok {
			f.files[dst] = data
			delete(f.files, rel)
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusNotFound)

	case http.MethodDelete:
		delete(f.files, rel)
		delete(f.dirs, rel)
		w.WriteHeader(http.StatusNoContent)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func davParent(rel string) string {
	if !strings.Contains(rel, "/") {
		return ""
	}
	return path.Dir(rel)
}

func TestWebDAVMountsOptInCRUDAndSecurity(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)
	bobUser, _ := env.repo.GetUserByUsername(context.Background(), "bob")
	origin := "http://example.local"

	remote := httptest.NewServer(newFakeWebDAVRemote("davuser", "dav-secret-999"))
	defer remote.Close()

	// 1. Par défaut : désactivé (opt-in)
	rec := env.doJSON(t, http.MethodGet, "/api/v1/admin/webdav-mounts", nil, aliceCookies, "")
	var adminList struct {
		WebDAVMountsEnabled bool `json:"webdavMountsEnabled"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminList)
	if adminList.WebDAVMountsEnabled {
		t.Fatal("les montages WebDAV externes doivent être désactivés par défaut")
	}

	// Test refusé tant que désactivé
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/webdav-mounts/test", map[string]any{
		"endpoint": remote.URL,
		"username": "davuser",
		"password": "dav-secret-999",
	}, aliceCookies, origin)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("attendait 403 tant que désactivé, reçu %d", rec.Code)
	}

	// 2. Active globalement
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/external-webdav", map[string]bool{"enabled": true}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("activation globale: %d", rec.Code)
	}

	// Test de connexion OK
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/webdav-mounts/test", map[string]any{
		"endpoint": remote.URL,
		"username": "davuser",
		"password": "dav-secret-999",
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("test connexion WebDAV: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Création d'un montage privé
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/webdav-mounts", map[string]any{
		"name":       "Nextcloud Perso",
		"endpoint":   remote.URL,
		"username":   "davuser",
		"password":   "dav-secret-999",
		"visibility": "private",
	}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create mount: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "dav-secret-999") {
		t.Fatal("le mot de passe WebDAV ne doit jamais être renvoyé dans la réponse JSON")
	}
	var created struct {
		ID          string `json:"id"`
		HasPassword bool   `json:"hasPassword"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if !created.HasPassword {
		t.Fatal("hasPassword devrait être true")
	}

	// Bob ne voit PAS un montage privé
	rec = env.doJSON(t, http.MethodGet, "/api/v1/webdav-mounts", nil, bobCookies, "")
	var bobList struct {
		Mounts []any `json:"mounts"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobList)
	if len(bobList.Mounts) != 0 {
		t.Fatalf("bob ne devrait pas voir le montage privé: %+v", bobList.Mounts)
	}

	// 4. Opérations fichiers : mkdir, upload, text, preview HTML bloqué 415, rename, delete
	rec = env.doJSON(t, http.MethodPost, "/api/v1/webdav-mounts/"+created.ID+"/folder", map[string]string{
		"path": "",
		"name": "Projets",
	}, aliceCookies, origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("mkdir: %d %s", rec.Code, rec.Body.String())
	}

	// Upload multipart d'un fichier HTML pour vérifier blocage 415 sur preview
	var mpb bytes.Buffer
	mw := multipart.NewWriter(&mpb)
	fw, _ := mw.CreateFormFile("file", "page.html")
	_, _ = fw.Write([]byte("<script>alert(1)</script>"))
	mw.Close()
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/webdav-mounts/"+created.ID+"/upload?path=Projets", &mpb)
	upReq.Host = "example.local"
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Origin", origin)
	for _, c := range aliceCookies {
		upReq.AddCookie(c)
	}
	upRec := httptest.NewRecorder()
	env.srv.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload status=%d body=%s", upRec.Code, upRec.Body.String())
	}

	// Preview HTML doit renvoyer 415
	rec = env.doJSON(t, http.MethodGet, "/api/v1/webdav-mounts/"+created.ID+"/preview?path=Projets/page.html", nil, aliceCookies, "")
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("attendait 415 sur preview HTML, reçu %d", rec.Code)
	}

	// Création note Markdown via /text
	rec = env.doJSON(t, http.MethodPut, "/api/v1/webdav-mounts/"+created.ID+"/text", map[string]string{
		"dir":     "Projets",
		"name":    "memo",
		"content": "# Bonjour WebDAV",
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("put text: %d %s", rec.Code, rec.Body.String())
	}

	// Téléchargement de la note
	rec = env.doJSON(t, http.MethodGet, "/api/v1/webdav-mounts/"+created.ID+"/download?path=Projets/memo.md", nil, aliceCookies, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "# Bonjour WebDAV" {
		t.Fatalf("download inattendu: %d %q", rec.Code, rec.Body.String())
	}

	// Renommage
	rec = env.doJSON(t, http.MethodPost, "/api/v1/webdav-mounts/"+created.ID+"/rename", map[string]any{
		"path":    "Projets/memo.md",
		"newName": "memo-final.md",
		"isDir":   false,
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Partage en lecture seule avec Bob
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/webdav-mounts/"+created.ID, map[string]any{
		"name":         "Nextcloud Bob",
		"endpoint":     remote.URL,
		"username":     "davuser",
		"visibility":   "user",
		"targetUserId": bobUser.ID,
		"readOnly":     true,
	}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("update mount: %d %s", rec.Code, rec.Body.String())
	}

	// Bob peut lister mais pas écrire (403)
	rec = env.doJSON(t, http.MethodGet, "/api/v1/webdav-mounts/"+created.ID+"/list?path=Projets", nil, bobCookies, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("bob list: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.doJSON(t, http.MethodPost, "/api/v1/webdav-mounts/"+created.ID+"/folder", map[string]string{
		"path": "Projets",
		"name": "Interdit",
	}, bobCookies, origin)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("attendait 403 en lecture seule, reçu %d", rec.Code)
	}

	// 6. Pause du montage -> 404
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/webdav-mounts/"+created.ID+"/toggle", map[string]bool{"enabled": false}, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("pause mount: %d", rec.Code)
	}
	rec = env.doJSON(t, http.MethodGet, "/api/v1/webdav-mounts/"+created.ID+"/list", nil, bobCookies, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("attendait 404 sur montage en pause, reçu %d", rec.Code)
	}

	// 7. Suppression du montage
	rec = env.doJSON(t, http.MethodDelete, "/api/v1/admin/webdav-mounts/"+created.ID, nil, aliceCookies, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete mount: %d", rec.Code)
	}
}
