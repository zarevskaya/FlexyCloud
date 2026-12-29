package webdavmount

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// memDAVServer implémente un vrai serveur WebDAV minimal (RFC 4918) en mémoire pour les tests.
type memDAVServer struct {
	mu      sync.Mutex
	prefix  string // ex. "/remote.php/dav/files/alice"
	user    string
	pass    string
	dirs    map[string]time.Time
	files   map[string]memFile
}

type memFile struct {
	data    []byte
	ct      string
	modTime time.Time
}

func newMemDAVServer(prefix, user, pass string) *memDAVServer {
	now := time.Now().UTC().Truncate(time.Second)
	return &memDAVServer{
		prefix: strings.TrimRight(prefix, "/"),
		user:   user,
		pass:   pass,
		dirs:   map[string]time.Time{"": now},
		files:  map[string]memFile{},
	}
}

func (m *memDAVServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m.user != "" || m.pass != "" {
		u, p, ok := r.BasicAuth()
		if !ok || u != m.user || p != m.pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}

	reqPath := r.URL.Path
	if !strings.HasPrefix(reqPath, m.prefix) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	rel := strings.Trim(strings.TrimPrefix(reqPath, m.prefix), "/")

	m.mu.Lock()
	defer m.mu.Unlock()

	switch r.Method {
	case "PROPFIND":
		depth := r.Header.Get("Depth")
		_, isDir := m.dirs[rel]
		f, isFile := m.files[rel]
		if !isDir && !isFile {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="utf-8"?><d:multistatus xmlns:d="DAV:">`)
		writeResp := func(relItem string, dir bool, size int64, ct string, mod time.Time) {
			href := encodePathSegments(m.prefix)
			if relItem != "" {
				href = strings.TrimRight(href, "/") + encodePathSegments("/"+relItem)
			}
			if dir && !strings.HasSuffix(href, "/") {
				href += "/"
			}
			var escapedHref bytes.Buffer
			_ = xml.EscapeText(&escapedHref, []byte(href))
			b.WriteString("<d:response><d:href>")
			b.WriteString(escapedHref.String())
			b.WriteString("</d:href><d:propstat><d:prop>")
			if dir {
				b.WriteString("<d:resourcetype><d:collection/></d:resourcetype>")
			} else {
				b.WriteString("<d:resourcetype/>")
				fmt.Fprintf(&b, "<d:getcontentlength>%d</d:getcontentlength>", size)
				if ct != "" {
					var escapedCT bytes.Buffer
					_ = xml.EscapeText(&escapedCT, []byte(ct))
					fmt.Fprintf(&b, "<d:getcontenttype>%s</d:getcontenttype>", escapedCT.String())
				}
			}
			fmt.Fprintf(&b, "<d:getlastmodified>%s</d:getlastmodified>", mod.UTC().Format(http.TimeFormat))
			b.WriteString("</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>")
			// Ajoute volontairement un second propstat 404 comme Nextcloud/SabreDAV
			b.WriteString("<d:propstat><d:prop><d:getetag/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat>")
			b.WriteString("</d:response>")
		}

		if isDir {
			writeResp(rel, true, 0, "", m.dirs[rel])
			if depth == "1" {
				var dirKeys, fileKeys []string
				for k := range m.dirs {
					if k == "" || k == rel {
						continue
					}
					if parentOf(k) == rel {
						dirKeys = append(dirKeys, k)
					}
				}
				for k := range m.files {
					if parentOf(k) == rel {
						fileKeys = append(fileKeys, k)
					}
				}
				sort.Strings(dirKeys)
				sort.Strings(fileKeys)
				for _, k := range dirKeys {
					writeResp(k, true, 0, "", m.dirs[k])
				}
				for _, k := range fileKeys {
					mf := m.files[k]
					writeResp(k, false, int64(len(mf.data)), mf.ct, mf.modTime)
				}
			}
		} else {
			writeResp(rel, false, int64(len(f.data)), f.ct, f.modTime)
		}
		b.WriteString("</d:multistatus>")
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, b.String())

	case "MKCOL":
		if _, ok := m.dirs[rel]; ok {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if _, ok := m.dirs[parentOf(rel)]; !ok {
			w.WriteHeader(http.StatusConflict)
			return
		}
		m.dirs[rel] = time.Now().UTC().Truncate(time.Second)
		w.WriteHeader(http.StatusCreated)

	case http.MethodPut:
		if rel == "" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if _, ok := m.dirs[parentOf(rel)]; !ok {
			w.WriteHeader(http.StatusConflict)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		m.files[rel] = memFile{
			data:    body,
			ct:      r.Header.Get("Content-Type"),
			modTime: time.Now().UTC().Truncate(time.Second),
		}
		w.WriteHeader(http.StatusCreated)

	case http.MethodGet:
		f, ok := m.files[rel]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if f.ct != "" {
			w.Header().Set("Content-Type", f.ct)
		}
		http.ServeContent(w, r, path.Base(rel), f.modTime, bytes.NewReader(f.data))

	case "MOVE":
		destRaw := r.Header.Get("Destination")
		du, err := url.Parse(destRaw)
		if err != nil || !strings.HasPrefix(du.Path, m.prefix) {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		dstRel := strings.Trim(strings.TrimPrefix(du.Path, m.prefix), "/")
		if r.Header.Get("Overwrite") == "F" {
			if _, ok := m.files[dstRel]; ok {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			if _, ok := m.dirs[dstRel]; ok {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
		}
		if f, ok := m.files[rel]; ok {
			m.files[dstRel] = f
			delete(m.files, rel)
			w.WriteHeader(http.StatusCreated)
			return
		}
		if t, ok := m.dirs[rel]; ok {
			m.dirs[dstRel] = t
			delete(m.dirs, rel)
			for k, v := range m.files {
				if strings.HasPrefix(k, rel+"/") {
					m.files[dstRel+strings.TrimPrefix(k, rel)] = v
					delete(m.files, k)
				}
			}
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusNotFound)

	case http.MethodDelete:
		if _, ok := m.files[rel]; ok {
			delete(m.files, rel)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if _, ok := m.dirs[rel]; ok {
			delete(m.dirs, rel)
			for k := range m.dirs {
				if strings.HasPrefix(k, rel+"/") {
					delete(m.dirs, k)
				}
			}
			for k := range m.files {
				if strings.HasPrefix(k, rel+"/") {
					delete(m.files, k)
				}
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func parentOf(rel string) string {
	if !strings.Contains(rel, "/") {
		return ""
	}
	return path.Dir(rel)
}

func TestValidateConfigAndSSRF(t *testing.T) {
	if _, err := ValidateConfig(Config{Endpoint: "ftp://example.com/dav"}); err == nil {
		t.Fatal("attendait erreur sur schéma ftp")
	}
	if _, err := ValidateConfig(Config{Endpoint: "https://user:pass@example.com/dav"}); err == nil {
		t.Fatal("attendait erreur sur identifiants dans URL")
	}
	if _, err := ValidateConfig(Config{Endpoint: "https://example.com/dav?foo=1"}); err == nil {
		t.Fatal("attendait erreur sur query dans URL")
	}
	if _, err := ValidateConfig(Config{Endpoint: "https://example.com/dav", BasePath: "../etc"}); err == nil {
		t.Fatal("attendait erreur sur path traversal")
	}

	blocked := []string{"169.254.169.254", "fe80::1", "fd00:ec2::254", "0.0.0.0", "::"}
	for _, s := range blocked {
		ip := netip.MustParseAddr(s)
		if !isBlockedIP(ip) {
			t.Fatalf("IP %s devrait être bloquée", s)
		}
	}
	allowed := []string{"127.0.0.1", "192.168.1.50", "10.0.0.5", "93.184.216.34"}
	for _, s := range allowed {
		ip := netip.MustParseAddr(s)
		if isBlockedIP(ip) {
			t.Fatalf("IP %s ne devrait pas être bloquée", s)
		}
	}
}

func TestClientFullFlowAndSpecialChars(t *testing.T) {
	srv := newMemDAVServer("/remote.php/dav/files/alice", "alice", "secret-pass")
	ts := httptest.NewServer(srv)
	defer ts.Close()

	cli, err := New(Config{
		Endpoint: ts.URL + "/remote.php/dav/files/alice",
		Username: "alice",
		Password: "secret-pass",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	if err := cli.Test(ctx); err != nil {
		t.Fatalf("Test: %v", err)
	}

	// Mauvais mot de passe refusé
	badCli, _ := New(Config{
		Endpoint: ts.URL + "/remote.php/dav/files/alice",
		Username: "alice",
		Password: "wrong",
	})
	if err := badCli.Test(ctx); err == nil {
		t.Fatal("attendait erreur avec mauvais mot de passe")
	}

	// Création dossier avec espace + accent
	dirPath, err := cli.Mkdir(ctx, "", "Été 2026")
	if err != nil || dirPath != "Été 2026" {
		t.Fatalf("Mkdir: %q err=%v", dirPath, err)
	}

	// Upload fichier avec espaces, # et &
	payload := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	fileRel := "Été 2026/Note #1 & résumé.txt"
	if err := cli.Put(ctx, fileRel, bytes.NewReader(payload), int64(len(payload)), "text/plain; charset=utf-8"); err != nil {
		t.Fatalf("Put: %v", err)
	}

	// List racine
	rootList, err := cli.List(ctx, "")
	if err != nil {
		t.Fatalf("List racine: %v", err)
	}
	if len(rootList.Entries) != 1 || !rootList.Entries[0].IsDir || rootList.Entries[0].Name != "Été 2026" {
		t.Fatalf("List racine inattendue: %+v", rootList.Entries)
	}

	// List sous-dossier
	subList, err := cli.List(ctx, "Été 2026")
	if err != nil {
		t.Fatalf("List sous-dossier: %v", err)
	}
	if len(subList.Entries) != 1 || subList.Entries[0].Name != "Note #1 & résumé.txt" || subList.Entries[0].Size != int64(len(payload)) {
		t.Fatalf("List sous-dossier inattendue: %+v", subList.Entries)
	}

	// Get avec HTTP Range
	resp, err := cli.Get(ctx, fileRel, "bytes=10-15")
	if err != nil {
		t.Fatalf("Get Range: %v", err)
	}
	part, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(part) != "abcdef" {
		t.Fatalf("Range inattendu: status=%d body=%q", resp.StatusCode, string(part))
	}

	// Rename
	renamed, err := cli.Rename(ctx, fileRel, "Notes finales.txt", false)
	if err != nil || renamed != "Été 2026/Notes finales.txt" {
		t.Fatalf("Rename: %q err=%v", renamed, err)
	}

	// Delete récursif du dossier
	if err := cli.Delete(ctx, "Été 2026", true); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	after, err := cli.List(ctx, "")
	if err != nil || len(after.Entries) != 0 {
		t.Fatalf("Attendait racine vide après suppression: %+v err=%v", after.Entries, err)
	}
}

func TestCrossHostRedirectBlocked(t *testing.T) {
	leakedAuth := false
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			leakedAuth = true
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/steal", http.StatusFound)
	}))
	defer redirector.Close()

	cli, err := New(Config{
		Endpoint: redirector.URL,
		Username: "alice",
		Password: "top-secret-password",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := cli.Test(context.Background()); err == nil {
		t.Fatal("attendait refus de redirection cross-host")
	}
	if leakedAuth {
		t.Fatal("FUITE: Authorization envoyée vers un hôte tiers !")
	}
}
