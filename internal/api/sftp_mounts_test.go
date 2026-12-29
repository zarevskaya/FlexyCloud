package api_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func startAPITestSFTP(t *testing.T) (host string, port int, rootDir, fp, pass string, stop func()) {
	t.Helper()
	rootDir = t.TempDir()
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, _ := ssh.NewSignerFromKey(hostPriv)
	fp = ssh.FingerprintSHA256(hostSigner.PublicKey())
	pass = "SecretSftp42!"

	srvCfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if c.User() == "nas" && string(p) == pass {
				return nil, nil
			}
			return nil, errors.New("denied")
		},
	}
	srvCfg.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	appendU32 := func(b []byte, v uint32) []byte {
		var tmp [4]byte
		binary.BigEndian.PutUint32(tmp[:], v)
		return append(b, tmp[:]...)
	}
	appendU64 := func(b []byte, v uint64) []byte {
		var tmp [8]byte
		binary.BigEndian.PutUint64(tmp[:], v)
		return append(b, tmp[:]...)
	}
	appendStr := func(b []byte, s string) []byte { return append(appendU32(b, uint32(len(s))), s...) }
	readStr := func(b []byte) (string, []byte) {
		n := binary.BigEndian.Uint32(b[:4])
		return string(b[4 : 4+n]), b[4+n:]
	}
	writePkt := func(w io.Writer, typ byte, pay []byte) {
		hdr := make([]byte, 5)
		binary.BigEndian.PutUint32(hdr[:4], uint32(1+len(pay)))
		hdr[4] = typ
		_, _ = w.Write(hdr)
		_, _ = w.Write(pay)
	}
	sendSt := func(w io.Writer, id, code uint32) {
		p := appendStr(appendStr(appendU32(appendU32(nil, id), code), ""), "")
		writePkt(w, 101, p)
	}
	encAttrs := func(fi os.FileInfo) []byte {
		mode := uint32(fi.Mode().Perm())
		if fi.IsDir() {
			mode |= 0o040000
		} else {
			mode |= 0o100000
		}
		b := appendU32(nil, 0x01|0x04|0x08)
		b = appendU64(b, uint64(fi.Size()))
		b = appendU32(b, mode)
		mt := uint32(fi.ModTime().Unix())
		return appendU32(appendU32(b, mt), mt)
	}

	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc, chans, reqs, err := ssh.NewServerConn(c, srvCfg)
				if err != nil {
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(reqs)
				for chReq := range chans {
					ch, sReqs, err := chReq.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer ch.Close()
						for r := range sReqs {
							if r.Type == "subsystem" && len(r.Payload) >= 4 && string(r.Payload[4:]) == "sftp" {
								_ = r.Reply(true, nil)
								files := map[string]*os.File{}
								dirs := map[string]struct {
									path string
									done bool
								}{}
								seq := 0
								for {
									hdr := make([]byte, 4)
									if _, err := io.ReadFull(ch, hdr); err != nil {
										return
									}
									buf := make([]byte, binary.BigEndian.Uint32(hdr))
									if _, err := io.ReadFull(ch, buf); err != nil {
										return
									}
									if buf[0] == 1 {
										writePkt(ch, 2, appendU32(nil, 3))
										continue
									}
									id := binary.BigEndian.Uint32(buf[1:5])
									rest := buf[5:]
									switch buf[0] {
									case 16: // realpath
										p, _ := readStr(rest)
										rp, err := filepath.EvalSymlinks(p)
										if err != nil {
											sendSt(ch, id, 2)
											continue
										}
										writePkt(ch, 104, appendU32(appendStr(appendStr(appendU32(appendU32(nil, id), 1), rp), rp), 0))
									case 7, 17: // lstat / stat
										p, _ := readStr(rest)
										fi, err := os.Stat(p)
										if err != nil {
											sendSt(ch, id, 2)
											continue
										}
										writePkt(ch, 105, append(appendU32(nil, id), encAttrs(fi)...))
									case 11: // opendir
										p, _ := readStr(rest)
										if _, err := os.ReadDir(p); err != nil {
											sendSt(ch, id, 2)
											continue
										}
										seq++
										h := "d" + strconv.Itoa(seq)
										dirs[h] = struct {
											path string
											done bool
										}{path: p}
										writePkt(ch, 102, appendStr(appendU32(nil, id), h))
									case 12: // readdir
										h, _ := readStr(rest)
										d := dirs[h]
										if d.done {
											sendSt(ch, id, 1)
											continue
										}
										d.done = true
										dirs[h] = d
										ents, _ := os.ReadDir(d.path)
										out := appendU32(appendU32(nil, id), uint32(len(ents)))
										for _, e := range ents {
											fi, _ := os.Lstat(filepath.Join(d.path, e.Name()))
											out = append(appendStr(appendStr(out, e.Name()), e.Name()), encAttrs(fi)...)
										}
										writePkt(ch, 104, out)
									case 3: // open
										p, r1 := readStr(rest)
										fl := binary.BigEndian.Uint32(r1[:4])
										of := os.O_RDONLY
										if fl&2 != 0 {
											of = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
										}
										f, err := os.OpenFile(p, of, 0o600)
										if err != nil {
											sendSt(ch, id, 2)
											continue
										}
										seq++
										h := "f" + strconv.Itoa(seq)
										files[h] = f
										writePkt(ch, 102, appendStr(appendU32(nil, id), h))
									case 5: // read
										h, r1 := readStr(rest)
										off := binary.BigEndian.Uint64(r1[:8])
										ln := binary.BigEndian.Uint32(r1[8:12])
										b := make([]byte, ln)
										n, err := files[h].ReadAt(b, int64(off))
										if n == 0 && errors.Is(err, io.EOF) {
											sendSt(ch, id, 1)
											continue
										}
										writePkt(ch, 103, append(appendU32(appendU32(nil, id), uint32(n)), b[:n]...))
									case 6: // write
										h, r1 := readStr(rest)
										off := binary.BigEndian.Uint64(r1[:8])
										dn := binary.BigEndian.Uint32(r1[8:12])
										_, _ = files[h].WriteAt(r1[12:12+dn], int64(off))
										sendSt(ch, id, 0)
									case 4: // close
										h, _ := readStr(rest)
										if f, ok := files[h]; ok {
											_ = f.Close()
											delete(files, h)
										}
										delete(dirs, h)
										sendSt(ch, id, 0)
									case 14: // mkdir
										p, _ := readStr(rest)
										_ = os.Mkdir(p, 0o700)
										sendSt(ch, id, 0)
									case 13, 15: // remove / rmdir
										p, _ := readStr(rest)
										_ = os.Remove(p)
										sendSt(ch, id, 0)
									case 18: // rename
										src, r1 := readStr(rest)
										dst, _ := readStr(r1)
										_ = os.Rename(src, dst)
										sendSt(ch, id, 0)
									}
								}
							}
							_ = r.Reply(false, nil)
						}
					}()
				}
			}(nc)
		}
	}()

	h, ps, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(ps)
	return h, p, rootDir, fp, pass, func() { _ = ln.Close() }
}

func TestSFTPMountsOptInVisibilityReadOnlyAndCRUD(t *testing.T) {
	env := newTestEnv(t, 4<<20)
	aliceCookies, bobCookies := setupAliceAndBob(t, env)
	bobUser, _ := env.repo.GetUserByUsername(context.Background(), "bob")

	host, port, rootDir, expectedFP, pass, stop := startAPITestSFTP(t)
	defer stop()

	// 1. Par défaut, SFTP est désactivé → probe bloqué en 403
	rec := env.doJSON(t, http.MethodPost, "/api/v1/admin/sftp-mounts/probe", map[string]any{
		"host": host, "port": port,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("probe SFTP désactivé: attendu 403, reçu %d", rec.Code)
	}

	// 2. Alice active SFTP globalement
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/sftp", map[string]bool{"enabled": true}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("activation SFTP: attendu 200, reçu %d", rec.Code)
	}

	// 3. Sonde empreinte SSH
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/sftp-mounts/probe", map[string]any{
		"host": host, "port": port,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("probe SFTP: attendu 200, reçu %d (%s)", rec.Code, rec.Body.String())
	}
	var probe struct {
		Fingerprint string `json:"fingerprint"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &probe)
	if probe.Fingerprint != expectedFP {
		t.Fatalf("empreinte reçue %q != attendue %q", probe.Fingerprint, expectedFP)
	}

	// 4. Création sans empreinte refusée (400)
	rec = env.doJSON(t, http.MethodPost, "/api/v1/admin/sftp-mounts", map[string]any{
		"name": "SansFP", "host": host, "port": port, "username": "nas", "basePath": rootDir,
		"authType": "password", "secret": pass, "visibility": "all",
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("création sans empreinte: attendu 400, reçu %d", rec.Code)
	}

	// 5. Alice crée 2 montages : privé admin + partagé pour Bob (RW)
	createMount := func(payload map[string]any) string {
		r := env.doJSON(t, http.MethodPost, "/api/v1/admin/sftp-mounts", payload, aliceCookies, "http://example.local")
		if r.Code != http.StatusCreated {
			t.Fatalf("create sftp mount: %d (%s)", r.Code, r.Body.String())
		}
		if strings.Contains(r.Body.String(), pass) {
			t.Fatalf("secret SSH ne doit jamais apparaître en JSON")
		}
		var out struct{ ID string }
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		return out.ID
	}

	privID := createMount(map[string]any{
		"name": "NAS Privé", "host": host, "port": port, "username": "nas", "basePath": rootDir,
		"authType": "password", "secret": pass, "hostFingerprint": probe.Fingerprint, "visibility": "private",
	})
	bobID := createMount(map[string]any{
		"name": "NAS Bob", "host": host, "port": port, "username": "nas", "basePath": rootDir,
		"authType": "password", "secret": pass, "hostFingerprint": probe.Fingerprint,
		"visibility": "user", "targetUserId": bobUser.ID, "readOnly": false,
	})

	// Bob ne voit pas privID
	req := httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/sftp-mounts/"+privID+"/list", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bob sur montage SFTP privé: attendu 404, reçu %d", rec.Code)
	}

	// Bob crée un fichier texte + vérifie l'aperçu + vérifie blocage HTML 415
	rec = env.doJSON(t, http.MethodPut, "/api/v1/sftp-mounts/"+bobID+"/text", map[string]string{
		"dir": "", "name": "notes", "content": "# Hello SFTP",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("put text SFTP: attendu 200, reçu %d (%s)", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/sftp-mounts/"+bobID+"/preview?path=notes.md", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "# Hello SFTP" {
		t.Fatalf("preview SFTP notes.md: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// HTML sur SFTP → aperçu inline refusé en 415
	rec = env.doJSON(t, http.MethodPut, "/api/v1/sftp-mounts/"+bobID+"/text", map[string]string{
		"dir": "", "name": "evil.html", "content": "<script>alert(1)</script>",
	}, bobCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("put html SFTP: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/sftp-mounts/"+bobID+"/preview?path=evil.html", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("preview HTML SFTP: attendu 415, reçu %d", rec.Code)
	}

	// Pause du montage Bob → 404 immédiat
	rec = env.doJSON(t, http.MethodPatch, "/api/v1/admin/sftp-mounts/"+bobID+"/toggle", map[string]bool{
		"enabled": false,
	}, aliceCookies, "http://example.local")
	if rec.Code != http.StatusOK {
		t.Fatalf("pause SFTP: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "http://example.local/api/v1/sftp-mounts/"+bobID+"/list", nil)
	for _, c := range bobCookies {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("après pause SFTP: attendu 404, reçu %d", rec.Code)
	}
}
