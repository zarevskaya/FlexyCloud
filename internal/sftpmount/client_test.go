package sftpmount

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

type mockSSHServer struct {
	host        string
	port        int
	rootDir     string
	fingerprint string
	clientKey   string
	password    string
	closeFn     func()
}

func startMockSFTPServer(t *testing.T) *mockSSHServer {
	t.Helper()
	rootDir := t.TempDir()

	// Clé hôte Ed25519
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen host key: %v", err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatalf("host signer: %v", err)
	}

	// Clé client Ed25519
	clientPub, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen client key: %v", err)
	}
	clientSSHPub, err := ssh.NewPublicKey(clientPub)
	if err != nil {
		t.Fatalf("client ssh pub: %v", err)
	}
	pemBlock, err := ssh.MarshalPrivateKey(clientPriv, "")
	if err != nil {
		t.Fatalf("marshal client key: %v", err)
	}
	clientKeyPEM := string(pem.EncodeToMemory(pemBlock))

	password := "SftpTestPass123!"
	srvCfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "sftpuser" && string(pass) == password {
				return nil, nil
			}
			return nil, errors.New("bad password")
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() == "sftpuser" && string(key.Marshal()) == string(clientSSHPub.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("bad key")
		},
	}
	srvCfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSSHConn(nc, srvCfg, rootDir)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return &mockSSHServer{
		host:        host,
		port:        port,
		rootDir:     rootDir,
		fingerprint: ssh.FingerprintSHA256(hostSigner.PublicKey()),
		clientKey:   clientKeyPEM,
		password:    password,
		closeFn:     func() { _ = ln.Close() },
	}
}

func serveSSHConn(nc net.Conn, cfg *ssh.ServerConfig, rootDir string) {
	defer nc.Close()
	sc, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	defer sc.Close()
	go ssh.DiscardRequests(reqs)
	for newChan := range chans {
		if newChan.ChannelType() != "session" {
			_ = newChan.Reject(ssh.UnknownChannelType, "unknown")
			continue
		}
		ch, requests, err := newChan.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer ch.Close()
			for req := range requests {
				if req.Type == "subsystem" && len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp" {
					_ = req.Reply(true, nil)
					serveSFTPSubsystem(ch, rootDir)
					return
				}
				_ = req.Reply(false, nil)
			}
		}()
	}
}

func encodeTestAttrs(fi os.FileInfo) []byte {
	var mode uint32 = uint32(fi.Mode().Perm())
	if fi.IsDir() {
		mode |= 0o040000
	} else if fi.Mode()&os.ModeSymlink != 0 {
		mode |= 0o120000
	} else {
		mode |= 0o100000
	}
	b := appendU32(nil, attrSize|attrPermissions|attrACModTime)
	b = appendU64(b, uint64(fi.Size()))
	b = appendU32(b, mode)
	mt := uint32(fi.ModTime().Unix())
	b = appendU32(b, mt)
	b = appendU32(b, mt)
	return b
}

func writeSrvPacket(w io.Writer, typ byte, payload []byte) {
	hdr := make([]byte, 5)
	binary.BigEndian.PutUint32(hdr[0:4], uint32(1+len(payload)))
	hdr[4] = typ
	_, _ = w.Write(hdr)
	_, _ = w.Write(payload)
}

func sendStatus(w io.Writer, id, code uint32, msg string) {
	p := appendU32(nil, id)
	p = appendU32(p, code)
	p = appendStr(p, msg)
	p = appendStr(p, "")
	writeSrvPacket(w, fxpStatus, p)
}

func serveSFTPSubsystem(rw io.ReadWriter, _ string) {
	type dirState struct {
		entries []os.DirEntry
		dirPath string
		done    bool
	}
	files := map[string]*os.File{}
	dirs := map[string]*dirState{}
	hseq := 0
	newHandle := func() string {
		hseq++
		return "h" + strconv.Itoa(hseq)
	}
	defer func() {
		for _, f := range files {
			_ = f.Close()
		}
	}()

	for {
		hdr := make([]byte, 4)
		if _, err := io.ReadFull(rw, hdr); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(hdr)
		buf := make([]byte, n)
		if _, err := io.ReadFull(rw, buf); err != nil {
			return
		}
		typ := buf[0]
		pay := buf[1:]
		if typ == fxpInit {
			writeSrvPacket(rw, fxpVersion, appendU32(nil, 3))
			continue
		}
		id, rest, err := readU32(pay)
		if err != nil {
			return
		}
		switch typ {
		case fxpRealpath:
			p, _, _ := readStr(rest)
			resolved, err := filepath.EvalSymlinks(p)
			if err != nil {
				sendStatus(rw, id, fxNoSuchFile, err.Error())
				continue
			}
			r := appendU32(nil, id)
			r = appendU32(r, 1)
			r = appendStr(r, resolved)
			r = appendStr(r, resolved)
			r = appendU32(r, 0)
			writeSrvPacket(rw, fxpName, r)
		case fxpStat, fxpLstat:
			p, _, _ := readStr(rest)
			var fi os.FileInfo
			if typ == fxpLstat {
				fi, err = os.Lstat(p)
			} else {
				fi, err = os.Stat(p)
			}
			if err != nil {
				sendStatus(rw, id, fxNoSuchFile, err.Error())
				continue
			}
			r := appendU32(nil, id)
			r = append(r, encodeTestAttrs(fi)...)
			writeSrvPacket(rw, fxpAttrs, r)
		case fxpOpenDir:
			p, _, _ := readStr(rest)
			ents, err := os.ReadDir(p)
			if err != nil {
				sendStatus(rw, id, fxNoSuchFile, err.Error())
				continue
			}
			h := newHandle()
			dirs[h] = &dirState{entries: ents, dirPath: p}
			r := appendU32(nil, id)
			r = appendStr(r, h)
			writeSrvPacket(rw, fxpHandle, r)
		case fxpReadDir:
			h, _, _ := readStr(rest)
			ds, ok := dirs[h]
			if !ok || ds.done {
				sendStatus(rw, id, fxEOF, "eof")
				continue
			}
			ds.done = true
			r := appendU32(nil, id)
			r = appendU32(r, uint32(len(ds.entries)))
			for _, e := range ds.entries {
				fi, _ := os.Lstat(filepath.Join(ds.dirPath, e.Name()))
				r = appendStr(r, e.Name())
				r = appendStr(r, e.Name())
				r = append(r, encodeTestAttrs(fi)...)
			}
			writeSrvPacket(rw, fxpName, r)
		case fxpOpen:
			p, r1, _ := readStr(rest)
			flags, _, _ := readU32(r1)
			var of int
			if flags&fxfWrite != 0 && flags&fxfRead != 0 {
				of = os.O_RDWR
			} else if flags&fxfWrite != 0 {
				of = os.O_WRONLY
			} else {
				of = os.O_RDONLY
			}
			if flags&fxfCreat != 0 {
				of |= os.O_CREATE
			}
			if flags&fxfTrunc != 0 {
				of |= os.O_TRUNC
			}
			f, err := os.OpenFile(p, of, 0o600)
			if err != nil {
				sendStatus(rw, id, fxNoSuchFile, err.Error())
				continue
			}
			h := newHandle()
			files[h] = f
			r := appendU32(nil, id)
			r = appendStr(r, h)
			writeSrvPacket(rw, fxpHandle, r)
		case fxpRead:
			h, r1, _ := readStr(rest)
			off, r2, _ := readU64(r1)
			ln, _, _ := readU32(r2)
			f, ok := files[h]
			if !ok {
				sendStatus(rw, id, fxNoSuchFile, "bad handle")
				continue
			}
			b := make([]byte, ln)
			n, err := f.ReadAt(b, int64(off))
			if n == 0 && errors.Is(err, io.EOF) {
				sendStatus(rw, id, fxEOF, "eof")
				continue
			}
			r := appendU32(nil, id)
			r = appendBytes(r, b[:n])
			writeSrvPacket(rw, fxpData, r)
		case fxpWrite:
			h, r1, _ := readStr(rest)
			off, r2, _ := readU64(r1)
			data, _, _ := readBytesSlice(r2)
			f, ok := files[h]
			if !ok {
				sendStatus(rw, id, fxNoSuchFile, "bad handle")
				continue
			}
			if _, err := f.WriteAt(data, int64(off)); err != nil {
				sendStatus(rw, id, fxPermissionDenied, err.Error())
				continue
			}
			sendStatus(rw, id, fxOK, "")
		case fxpClose:
			h, _, _ := readStr(rest)
			if f, ok := files[h]; ok {
				_ = f.Close()
				delete(files, h)
			}
			delete(dirs, h)
			sendStatus(rw, id, fxOK, "")
		case fxpMkdir:
			p, _, _ := readStr(rest)
			if err := os.Mkdir(p, 0o700); err != nil {
				sendStatus(rw, id, fxPermissionDenied, err.Error())
				continue
			}
			sendStatus(rw, id, fxOK, "")
		case fxpRename:
			src, r1, _ := readStr(rest)
			dst, _, _ := readStr(r1)
			if err := os.Rename(src, dst); err != nil {
				sendStatus(rw, id, fxPermissionDenied, err.Error())
				continue
			}
			sendStatus(rw, id, fxOK, "")
		case fxpRemove:
			p, _, _ := readStr(rest)
			if err := os.Remove(p); err != nil {
				sendStatus(rw, id, fxNoSuchFile, err.Error())
				continue
			}
			sendStatus(rw, id, fxOK, "")
		case fxpRmdir:
			p, _, _ := readStr(rest)
			if err := os.Remove(p); err != nil {
				sendStatus(rw, id, fxPermissionDenied, err.Error())
				continue
			}
			sendStatus(rw, id, fxOK, "")
		default:
			sendStatus(rw, id, fxPermissionDenied, "unsupported")
		}
	}
}

func TestSFTPProbeStrictHostKeyAuthAndCRUD(t *testing.T) {
	srv := startMockSFTPServer(t)
	defer srv.closeFn()
	ctx := context.Background()

	// 1. ProbeHostKey récupère l'empreinte exacte sans envoyer d'identifiant
	probe, err := ProbeHostKey(ctx, srv.host, srv.port)
	if err != nil {
		t.Fatalf("ProbeHostKey: %v", err)
	}
	if probe.Fingerprint != srv.fingerprint || probe.KeyType != "ssh-ed25519" {
		t.Fatalf("probe inattendu: %+v (attendu %s)", probe, srv.fingerprint)
	}

	// 2. Mauvaise empreinte → connexion refusée AVANT authentification
	if _, err := Dial(ctx, Config{
		Host:            srv.host,
		Port:            srv.port,
		Username:        "sftpuser",
		BasePath:        srv.rootDir,
		AuthType:        "password",
		Secret:          srv.password,
		HostFingerprint: "SHA256:mauvaiseempreinte",
	}); !errors.Is(err, ErrHostKeyMismatch) {
		t.Fatalf("attendu ErrHostKeyMismatch, reçu: %v", err)
	}

	// 3. Connexion par clé privée Ed25519 + CRUD complet
	cli, err := Dial(ctx, Config{
		Host:            srv.host,
		Port:            srv.port,
		Username:        "sftpuser",
		BasePath:        srv.rootDir,
		AuthType:        "key",
		Secret:          srv.clientKey,
		HostFingerprint: probe.Fingerprint,
	})
	if err != nil {
		t.Fatalf("Dial key: %v", err)
	}
	defer cli.Close()

	if _, err := cli.Mkdir("", "Docs"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if _, err := cli.PutStream("Docs/bonjour.md", strings.NewReader("# Salut SFTP\n0123456789"), 1<<20); err != nil {
		t.Fatalf("PutStream: %v", err)
	}

	entries, err := cli.List("Docs")
	if err != nil || len(entries) != 1 || entries[0].Name != "bonjour.md" {
		t.Fatalf("List Docs inattendu: %+v, err=%v", entries, err)
	}

	// Lecture partielle (offset + limit, équivalent HTTP Range)
	rc, attrs, err := cli.OpenRead("Docs/bonjour.md", 2, 10)
	if err != nil {
		t.Fatalf("OpenRead: %v", err)
	}
	part, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(part) != "Salut SFTP" || attrs.Size != 23 {
		t.Fatalf("OpenRead part=%q size=%d", string(part), attrs.Size)
	}

	// Renommage + suppression récursive
	if _, err := cli.Rename("Docs/bonjour.md", "final.md"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if err := cli.RemoveDirRecursive("Docs"); err != nil {
		t.Fatalf("RemoveDirRecursive: %v", err)
	}
	after, _ := cli.List("")
	if len(after) != 0 {
		t.Fatalf("racine non vide après suppression: %+v", after)
	}

	// 4. Vérifie qu'une évasion par ".." est bloquée
	if _, err := cli.List("../etc"); err == nil {
		t.Fatalf("chemin ../etc aurait dû être refusé")
	}

	// 5. Connexion par mot de passe fonctionne aussi
	cliPw, err := Dial(ctx, Config{
		Host:            srv.host,
		Port:            srv.port,
		Username:        "sftpuser",
		BasePath:        srv.rootDir,
		AuthType:        "password",
		Secret:          srv.password,
		HostFingerprint: probe.Fingerprint,
	})
	if err != nil {
		t.Fatalf("Dial password: %v", err)
	}
	_ = cliPw.Close()
}

func TestSFTPSSRFBlocksMetadata(t *testing.T) {
	_, err := ProbeHostKey(context.Background(), "169.254.169.254", 22)
	if err == nil || !strings.Contains(err.Error(), "bloquée") {
		t.Fatalf("attendu blocage SSRF métadonnées, reçu: %v", err)
	}
}
