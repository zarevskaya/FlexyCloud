package sftpmount

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Constantes du protocole SFTP v3 (draft-ietf-secsh-filexfer-02)
const (
	fxpInit     byte = 1
	fxpVersion  byte = 2
	fxpOpen     byte = 3
	fxpClose    byte = 4
	fxpRead     byte = 5
	fxpWrite    byte = 6
	fxpLstat    byte = 7
	fxpStat     byte = 17
	fxpOpenDir  byte = 11
	fxpReadDir  byte = 12
	fxpRemove   byte = 13
	fxpMkdir    byte = 14
	fxpRmdir    byte = 15
	fxpRealpath byte = 16
	fxpRename   byte = 18

	fxpStatus byte = 101
	fxpHandle byte = 102
	fxpData   byte = 103
	fxpName   byte = 104
	fxpAttrs  byte = 105

	fxOK               uint32 = 0
	fxEOF              uint32 = 1
	fxNoSuchFile       uint32 = 2
	fxPermissionDenied uint32 = 3

	fxfRead   uint32 = 0x00000001
	fxfWrite  uint32 = 0x00000002
	fxfCreat  uint32 = 0x00000008
	fxfTrunc  uint32 = 0x00000010
	fxfExcl   uint32 = 0x00000020

	attrSize        uint32 = 0x00000001
	attrUIDGID      uint32 = 0x00000002
	attrPermissions uint32 = 0x00000004
	attrACModTime   uint32 = 0x00000008
	attrExtended    uint32 = 0x80000000

	sftpChunkSize = 64 * 1024
	maxPacketSize = 4 << 20
)

var (
	ErrNotFound         = errors.New("fichier ou dossier SFTP introuvable")
	ErrPermissionDenied = errors.New("permission refusée sur le serveur SFTP")
	ErrHostKeyMismatch  = errors.New("empreinte SSH différente de celle enregistrée (connexion refusée)")
	ErrPathEscape       = errors.New("chemin hors du dossier racine autorisé")
)

type Config struct {
	Host            string
	Port            int
	Username        string
	BasePath        string
	AuthType        string // "password" | "key"
	Secret          string // mot de passe ou clé privée PEM
	Passphrase      string // optionnel pour clé privée chiffrée
	HostFingerprint string // SHA256:... obligatoire pour toute connexion authentifiée
}

type ProbeResult struct {
	Fingerprint string `json:"fingerprint"`
	KeyType     string `json:"keyType"`
}

type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

type FileAttrs struct {
	Size    int64
	Mode    uint32
	ModTime int64
	IsDir   bool
	IsLink  bool
}

/* ---------- Validation & anti-SSRF ---------- */

func ValidateConfig(cfg Config, requireFingerprint bool) (Config, error) {
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" || len(cfg.Host) > 253 || strings.ContainsAny(cfg.Host, " /\t\r\n:@") {
		return Config{}, errors.New("nom d'hôte ou IP SSH invalide")
	}
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, errors.New("port SSH invalide (1 à 65535)")
	}
	cfg.Username = strings.TrimSpace(cfg.Username)
	if cfg.Username == "" || len(cfg.Username) > 128 || strings.ContainsAny(cfg.Username, "\r\n\x00") {
		return Config{}, errors.New("identifiant SSH requis")
	}
	cfg.BasePath = CleanBasePath(cfg.BasePath)

	cfg.AuthType = strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if cfg.AuthType == "" {
		cfg.AuthType = "key"
	}
	if cfg.AuthType != "key" && cfg.AuthType != "password" {
		return Config{}, errors.New("type d'authentification invalide (key ou password)")
	}
	if cfg.Secret == "" {
		return Config{}, errors.New("clé privée ou mot de passe SSH requis")
	}
	cfg.HostFingerprint = strings.TrimSpace(cfg.HostFingerprint)
	if requireFingerprint && !strings.HasPrefix(cfg.HostFingerprint, "SHA256:") {
		return Config{}, errors.New("empreinte SSH (SHA256:…) requise — récupérez et confirmez d'abord l'empreinte du serveur")
	}
	return cfg, nil
}

func CleanBasePath(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if s == "" || s == "/" {
		return "/"
	}
	p := path.Clean("/" + s)
	if p == "." || p == "" {
		return "/"
	}
	return p
}

// CleanRelPath nettoie un chemin relatif à l'intérieur du montage SFTP (jamais de .., jamais absolu).
func CleanRelPath(raw string) (string, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	s = strings.Trim(s, "/")
	if s == "" {
		return "", nil
	}
	for _, r := range s {
		if r == 0 || r < 32 || r == 127 {
			return "", errors.New("caractères de contrôle interdits dans le chemin")
		}
	}
	parts := strings.Split(s, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return "", errors.New("chemin SFTP invalide")
		}
		out = append(out, p)
	}
	return strings.Join(out, "/"), nil
}

func isMetadataBlockedIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	blocked := []netip.Prefix{
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("fe80::/10"),
		netip.MustParsePrefix("fd00:ec2::254/128"),
	}
	for _, pref := range blocked {
		if pref.Contains(addr) {
			return true
		}
	}
	return false
}

func dialSafeTCP(ctx context.Context, host string, port int) (net.Conn, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errors.New("résolution DNS vide")
	}
	for _, ip := range ips {
		if isMetadataBlockedIP(ip) {
			return nil, fmt.Errorf("adresse bloquée par sécurité (%s)", ip.String())
		}
	}
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	target := net.JoinHostPort(ips[0].Unmap().String(), strconv.Itoa(port))
	return d.DialContext(ctx, "tcp", target)
}

/* ---------- Sonde d'empreinte SSH (zéro identifiant envoyé) ---------- */

var errProbeCaptured = errors.New("probe-captured")

// ProbeHostKey récupère uniquement l'empreinte SHA-256 de la clé d'hôte du serveur SSH,
// sans jamais envoyer de mot de passe ni de clé privée.
func ProbeHostKey(ctx context.Context, host string, port int) (ProbeResult, error) {
	host = strings.TrimSpace(host)
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " /\t\r\n:@") {
		return ProbeResult{}, errors.New("nom d'hôte ou IP SSH invalide")
	}
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return ProbeResult{}, errors.New("port SSH invalide")
	}

	rawConn, err := dialSafeTCP(ctx, host, port)
	if err != nil {
		return ProbeResult{}, err
	}
	defer rawConn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = rawConn.SetDeadline(dl)
	} else {
		_ = rawConn.SetDeadline(time.Now().Add(10 * time.Second))
	}

	var res ProbeResult
	cfg := &ssh.ClientConfig{
		User: "probe",
		Auth: []ssh.AuthMethod{}, // aucun identifiant envoyé !
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			res.Fingerprint = ssh.FingerprintSHA256(key)
			res.KeyType = key.Type()
			return errProbeCaptured
		},
		Timeout: 10 * time.Second,
	}
	c, _, _, err := ssh.NewClientConn(rawConn, net.JoinHostPort(host, strconv.Itoa(port)), cfg)
	if c != nil {
		_ = c.Close()
	}
	if res.Fingerprint != "" {
		return res, nil
	}
	if err != nil {
		return ProbeResult{}, fmt.Errorf("récupération empreinte SSH échouée: %w", err)
	}
	return ProbeResult{}, errors.New("aucune clé d'hôte SSH reçue")
}

/* ---------- Client SFTP v3 pur Go ---------- */

type Client struct {
	sshConn  *ssh.Client
	sess     *ssh.Session
	stdin    io.WriteCloser
	stdout   io.Reader
	basePath string
	realBase string
	mu       sync.Mutex
	nextID   uint32
}

func Dial(ctx context.Context, rawCfg Config) (*Client, error) {
	cfg, err := ValidateConfig(rawCfg, true)
	if err != nil {
		return nil, err
	}

	var authMethods []ssh.AuthMethod
	if cfg.AuthType == "key" {
		var signer ssh.Signer
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cfg.Secret), []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cfg.Secret))
		}
		if err != nil {
			return nil, fmt.Errorf("clé privée SSH invalide : %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	} else {
		pw := cfg.Secret
		authMethods = append(authMethods,
			ssh.Password(pw),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				ans := make([]string, len(questions))
				for i := range questions {
					ans[i] = pw
				}
				return ans, nil
			}),
		)
	}

	rawConn, err := dialSafeTCP(ctx, cfg.Host, cfg.Port)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = rawConn.SetDeadline(dl)
	}

	sshCfg := &ssh.ClientConfig{
		User: cfg.Username,
		Auth: authMethods,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			got := ssh.FingerprintSHA256(key)
			if got != cfg.HostFingerprint {
				return fmt.Errorf("%w (reçue %s)", ErrHostKeyMismatch, got)
			}
			return nil
		},
		Timeout: 12 * time.Second,
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, sshCfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, err
	}
	// Retire la deadline d'ouverture une fois connecté pour permettre les gros transferts en flux
	_ = rawConn.SetDeadline(time.Time{})

	sshClient := ssh.NewClient(c, chans, reqs)
	sess, err := sshClient.NewSession()
	if err != nil {
		_ = sshClient.Close()
		return nil, err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		_ = sshClient.Close()
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		_ = sshClient.Close()
		return nil, err
	}
	if err := sess.RequestSubsystem("sftp"); err != nil {
		_ = sess.Close()
		_ = sshClient.Close()
		return nil, fmt.Errorf("sous-système SFTP indisponible : %w", err)
	}

	cli := &Client{
		sshConn:  sshClient,
		sess:     sess,
		stdin:    stdin,
		stdout:   stdout,
		basePath: cfg.BasePath,
		realBase: cfg.BasePath,
	}
	if err := cli.initProtocol(); err != nil {
		_ = cli.Close()
		return nil, err
	}
	// Résout le chemin réel de basePath pour vérifier les évasions par liens symboliques
	if rp, err := cli.realpathRaw(cfg.BasePath); err == nil && rp != "" {
		cli.realBase = CleanBasePath(rp)
	}
	return cli, nil
}

func (c *Client) Close() error {
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.sess != nil {
		_ = c.sess.Close()
	}
	if c.sshConn != nil {
		return c.sshConn.Close()
	}
	return nil
}

func (c *Client) resolveRemote(rel string) (string, error) {
	clean, err := CleanRelPath(rel)
	if err != nil {
		return "", err
	}
	if clean == "" {
		return c.basePath, nil
	}
	if c.basePath == "/" {
		return "/" + clean, nil
	}
	return c.basePath + "/" + clean, nil
}

func (c *Client) ensureInsideBase(remotePath string) error {
	rp, err := c.realpathRaw(remotePath)
	if err != nil {
		// Si la cible n'existe pas encore (ex. upload), vérifie le dossier parent
		parent := path.Dir(remotePath)
		rp, err = c.realpathRaw(parent)
		if err != nil {
			return err
		}
	}
	rp = CleanBasePath(rp)
	if c.realBase == "/" {
		return nil
	}
	if rp != c.realBase && !strings.HasPrefix(rp, c.realBase+"/") {
		return ErrPathEscape
	}
	return nil
}

/* ---------- Couche paquet binaire SFTP v3 ---------- */

func (c *Client) writePacket(typ byte, payload []byte) error {
	pktLen := uint32(1 + len(payload))
	hdr := make([]byte, 5)
	binary.BigEndian.PutUint32(hdr[0:4], pktLen)
	hdr[4] = typ
	if _, err := c.stdin.Write(hdr); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := c.stdin.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) readPacket() (byte, []byte, error) {
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(c.stdout, hdr); err != nil {
		return 0, nil, err
	}
	pktLen := binary.BigEndian.Uint32(hdr)
	if pktLen < 1 || pktLen > maxPacketSize {
		return 0, nil, fmt.Errorf("paquet SFTP invalide (%d octets)", pktLen)
	}
	buf := make([]byte, pktLen)
	if _, err := io.ReadFull(c.stdout, buf); err != nil {
		return 0, nil, err
	}
	return buf[0], buf[1:], nil
}

func (c *Client) initProtocol() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := make([]byte, 4)
	binary.BigEndian.PutUint32(p, 3)
	if err := c.writePacket(fxpInit, p); err != nil {
		return err
	}
	typ, _, err := c.readPacket()
	if err != nil {
		return err
	}
	if typ != fxpVersion {
		return fmt.Errorf("réponse SFTP INIT inattendue (%d)", typ)
	}
	return nil
}

func appendU32(b []byte, v uint32) []byte {
	var tmp [4]byte
	binary.BigEndian.PutUint32(tmp[:], v)
	return append(b, tmp[:]...)
}

func appendU64(b []byte, v uint64) []byte {
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], v)
	return append(b, tmp[:]...)
}

func appendStr(b []byte, s string) []byte {
	b = appendU32(b, uint32(len(s)))
	return append(b, s...)
}

func appendBytes(b []byte, d []byte) []byte {
	b = appendU32(b, uint32(len(d)))
	return append(b, d...)
}

func readU32(b []byte) (uint32, []byte, error) {
	if len(b) < 4 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return binary.BigEndian.Uint32(b[:4]), b[4:], nil
}

func readU64(b []byte) (uint64, []byte, error) {
	if len(b) < 8 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return binary.BigEndian.Uint64(b[:8]), b[8:], nil
}

func readStr(b []byte) (string, []byte, error) {
	n, rest, err := readU32(b)
	if err != nil || uint64(len(rest)) < uint64(n) {
		return "", nil, io.ErrUnexpectedEOF
	}
	return string(rest[:n]), rest[n:], nil
}

func readBytesSlice(b []byte) ([]byte, []byte, error) {
	n, rest, err := readU32(b)
	if err != nil || uint64(len(rest)) < uint64(n) {
		return nil, nil, io.ErrUnexpectedEOF
	}
	return rest[:n], rest[n:], nil
}

func parseAttrs(b []byte) (FileAttrs, []byte, error) {
	flags, rest, err := readU32(b)
	if err != nil {
		return FileAttrs{}, nil, err
	}
	var a FileAttrs
	if flags&attrSize != 0 {
		sz, r, err := readU64(rest)
		if err != nil {
			return FileAttrs{}, nil, err
		}
		a.Size = int64(sz)
		rest = r
	}
	if flags&attrUIDGID != 0 {
		if _, rest, err = readU32(rest); err != nil {
			return FileAttrs{}, nil, err
		}
		if _, rest, err = readU32(rest); err != nil {
			return FileAttrs{}, nil, err
		}
	}
	if flags&attrPermissions != 0 {
		mode, r, err := readU32(rest)
		if err != nil {
			return FileAttrs{}, nil, err
		}
		a.Mode = mode
		ft := mode & 0o170000
		a.IsDir = ft == 0o040000
		a.IsLink = ft == 0o120000
		rest = r
	}
	if flags&attrACModTime != 0 {
		if _, rest, err = readU32(rest); err != nil {
			return FileAttrs{}, nil, err
		}
		mt, r, err := readU32(rest)
		if err != nil {
			return FileAttrs{}, nil, err
		}
		a.ModTime = int64(mt)
		rest = r
	}
	if flags&attrExtended != 0 {
		cnt, r, err := readU32(rest)
		if err != nil {
			return FileAttrs{}, nil, err
		}
		rest = r
		for i := uint32(0); i < cnt; i++ {
			if _, rest, err = readStr(rest); err != nil {
				return FileAttrs{}, nil, err
			}
			if _, rest, err = readStr(rest); err != nil {
				return FileAttrs{}, nil, err
			}
		}
	}
	return a, rest, nil
}

func parseStatusErr(payload []byte) error {
	code, rest, err := readU32(payload)
	if err != nil {
		return err
	}
	msg, _, _ := readStr(rest)
	switch code {
	case fxOK:
		return nil
	case fxEOF:
		return io.EOF
	case fxNoSuchFile:
		return ErrNotFound
	case fxPermissionDenied:
		return ErrPermissionDenied
	default:
		if msg != "" {
			return fmt.Errorf("SFTP erreur %d : %s", code, msg)
		}
		return fmt.Errorf("SFTP erreur %d", code)
	}
}

func (c *Client) roundTrip(typ byte, body []byte) (byte, []byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	id := c.nextID
	pkt := make([]byte, 0, 4+len(body))
	pkt = appendU32(pkt, id)
	pkt = append(pkt, body...)
	if err := c.writePacket(typ, pkt); err != nil {
		return 0, nil, err
	}
	rTyp, rPay, err := c.readPacket()
	if err != nil {
		return 0, nil, err
	}
	rid, rest, err := readU32(rPay)
	if err != nil {
		return 0, nil, err
	}
	if rid != id {
		return 0, nil, errors.New("désynchronisation ID paquet SFTP")
	}
	return rTyp, rest, nil
}

func (c *Client) realpathRaw(p string) (string, error) {
	typ, rest, err := c.roundTrip(fxpRealpath, appendStr(nil, p))
	if err != nil {
		return "", err
	}
	if typ == fxpStatus {
		return "", parseStatusErr(rest)
	}
	if typ != fxpName {
		return "", fmt.Errorf("réponse REALPATH inattendue (%d)", typ)
	}
	cnt, rest, err := readU32(rest)
	if err != nil || cnt == 0 {
		return "", errors.New("REALPATH vide")
	}
	name, _, err := readStr(rest)
	return name, err
}

func (c *Client) statRaw(remotePath string, lstat bool) (FileAttrs, error) {
	op := fxpStat
	if lstat {
		op = fxpLstat
	}
	typ, rest, err := c.roundTrip(op, appendStr(nil, remotePath))
	if err != nil {
		return FileAttrs{}, err
	}
	if typ == fxpStatus {
		return FileAttrs{}, parseStatusErr(rest)
	}
	if typ != fxpAttrs {
		return FileAttrs{}, fmt.Errorf("réponse STAT inattendue (%d)", typ)
	}
	attrs, _, err := parseAttrs(rest)
	return attrs, err
}

func (c *Client) closeHandle(handle []byte) {
	_, _, _ = c.roundTrip(fxpClose, appendBytes(nil, handle))
}

/* ---------- Opérations publiques confinées dans basePath ---------- */

func (c *Client) List(relDir string) ([]Entry, error) {
	remote, err := c.resolveRemote(relDir)
	if err != nil {
		return nil, err
	}
	if err := c.ensureInsideBase(remote); err != nil {
		return nil, err
	}
	cleanRel, _ := CleanRelPath(relDir)

	typ, rest, err := c.roundTrip(fxpOpenDir, appendStr(nil, remote))
	if err != nil {
		return nil, err
	}
	if typ == fxpStatus {
		return nil, parseStatusErr(rest)
	}
	if typ != fxpHandle {
		return nil, fmt.Errorf("réponse OPENDIR inattendue (%d)", typ)
	}
	handle, _, err := readBytesSlice(rest)
	if err != nil {
		return nil, err
	}
	defer c.closeHandle(handle)

	out := []Entry{}
	for {
		typ, rest, err := c.roundTrip(fxpReadDir, appendBytes(nil, handle))
		if err != nil {
			return nil, err
		}
		if typ == fxpStatus {
			stErr := parseStatusErr(rest)
			if errors.Is(stErr, io.EOF) {
				break
			}
			return nil, stErr
		}
		if typ != fxpName {
			return nil, fmt.Errorf("réponse READDIR inattendue (%d)", typ)
		}
		cnt, cur, err := readU32(rest)
		if err != nil {
			return nil, err
		}
		for i := uint32(0); i < cnt; i++ {
			var fname string
			fname, cur, err = readStr(cur)
			if err != nil {
				return nil, err
			}
			// longname (ignoré)
			if _, cur, err = readStr(cur); err != nil {
				return nil, err
			}
			var attrs FileAttrs
			attrs, cur, err = parseAttrs(cur)
			if err != nil {
				return nil, err
			}
			if fname == "." || fname == ".." || fname == "" || strings.Contains(fname, "/") {
				continue
			}
			entryPath := fname
			if cleanRel != "" {
				entryPath = cleanRel + "/" + fname
			}
			// Si lien symbolique, vérifie qu'il pointe bien à l'intérieur de basePath (sinon ignoré)
			if attrs.IsLink {
				childRemote := path.Join(remote, fname)
				if err := c.ensureInsideBase(childRemote); err != nil {
					continue
				}
				if targetAttrs, sErr := c.statRaw(childRemote, false); sErr == nil {
					attrs = targetAttrs
				} else {
					continue
				}
			}
			out = append(out, Entry{
				Name:    fname,
				Path:    entryPath,
				IsDir:   attrs.IsDir,
				Size:    attrs.Size,
				ModTime: attrs.ModTime,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (c *Client) Stat(relPath string) (FileAttrs, error) {
	remote, err := c.resolveRemote(relPath)
	if err != nil {
		return FileAttrs{}, err
	}
	if err := c.ensureInsideBase(remote); err != nil {
		return FileAttrs{}, err
	}
	return c.statRaw(remote, false)
}

type sftpFileReader struct {
	cli    *Client
	handle []byte
	offset uint64
	limit  int64 // -1 = jusqu'à EOF
	read   int64
	buf    []byte
	closed bool
}

func (r *sftpFileReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, io.EOF
	}
	if r.limit >= 0 && r.read >= r.limit {
		return 0, io.EOF
	}
	if len(r.buf) == 0 {
		want := uint32(sftpChunkSize)
		if r.limit >= 0 && r.limit-r.read < int64(want) {
			want = uint32(r.limit - r.read)
		}
		req := appendBytes(nil, r.handle)
		req = appendU64(req, r.offset)
		req = appendU32(req, want)
		typ, rest, err := r.cli.roundTrip(fxpRead, req)
		if err != nil {
			return 0, err
		}
		if typ == fxpStatus {
			return 0, parseStatusErr(rest)
		}
		if typ != fxpData {
			return 0, fmt.Errorf("réponse READ inattendue (%d)", typ)
		}
		data, _, err := readBytesSlice(rest)
		if err != nil {
			return 0, err
		}
		if len(data) == 0 {
			return 0, io.EOF
		}
		r.offset += uint64(len(data))
		r.buf = data
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	r.read += int64(n)
	return n, nil
}

func (r *sftpFileReader) Close() error {
	if !r.closed {
		r.closed = true
		r.cli.closeHandle(r.handle)
	}
	return nil
}

// OpenRead ouvre un fichier distant en lecture streaming à partir d'un offset (support HTTP Range natif).
func (c *Client) OpenRead(relPath string, offset int64, limit int64) (io.ReadCloser, FileAttrs, error) {
	remote, err := c.resolveRemote(relPath)
	if err != nil {
		return nil, FileAttrs{}, err
	}
	if err := c.ensureInsideBase(remote); err != nil {
		return nil, FileAttrs{}, err
	}
	attrs, err := c.statRaw(remote, false)
	if err != nil {
		return nil, FileAttrs{}, err
	}
	if attrs.IsDir {
		return nil, FileAttrs{}, errors.New("impossible de télécharger un dossier comme fichier")
	}

	req := appendStr(nil, remote)
	req = appendU32(req, fxfRead)
	req = appendU32(req, 0) // attrs flags = 0
	typ, rest, err := c.roundTrip(fxpOpen, req)
	if err != nil {
		return nil, FileAttrs{}, err
	}
	if typ == fxpStatus {
		return nil, FileAttrs{}, parseStatusErr(rest)
	}
	if typ != fxpHandle {
		return nil, FileAttrs{}, fmt.Errorf("réponse OPEN inattendue (%d)", typ)
	}
	handle, _, err := readBytesSlice(rest)
	if err != nil {
		return nil, FileAttrs{}, err
	}
	if offset < 0 {
		offset = 0
	}
	return &sftpFileReader{
		cli:    c,
		handle: handle,
		offset: uint64(offset),
		limit:  limit,
	}, attrs, nil
}

// PutStream écrit un flux en streaming pur (paquets de 64 Ko) vers le serveur SFTP.
func (c *Client) PutStream(relPath string, r io.Reader, maxBytes int64) (int64, error) {
	remote, err := c.resolveRemote(relPath)
	if err != nil {
		return 0, err
	}
	if err := c.ensureInsideBase(remote); err != nil {
		return 0, err
	}

	req := appendStr(nil, remote)
	req = appendU32(req, fxfWrite|fxfCreat|fxfTrunc)
	req = appendU32(req, 0)
	typ, rest, err := c.roundTrip(fxpOpen, req)
	if err != nil {
		return 0, err
	}
	if typ == fxpStatus {
		return 0, parseStatusErr(rest)
	}
	if typ != fxpHandle {
		return 0, fmt.Errorf("réponse OPEN écriture inattendue (%d)", typ)
	}
	handle, _, err := readBytesSlice(rest)
	if err != nil {
		return 0, err
	}
	defer c.closeHandle(handle)

	buf := make([]byte, sftpChunkSize)
	var offset uint64
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			if maxBytes > 0 && int64(offset)+int64(n) > maxBytes {
				return int64(offset), errors.New("fichier trop volumineux")
			}
			wReq := appendBytes(nil, handle)
			wReq = appendU64(wReq, offset)
			wReq = appendBytes(wReq, buf[:n])
			wTyp, wRest, wErr := c.roundTrip(fxpWrite, wReq)
			if wErr != nil {
				return int64(offset), wErr
			}
			if wTyp == fxpStatus {
				if stErr := parseStatusErr(wRest); stErr != nil {
					return int64(offset), stErr
				}
			}
			offset += uint64(n)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return int64(offset), readErr
		}
	}
	return int64(offset), nil
}

func (c *Client) Mkdir(relParent, name string) (string, error) {
	cleanName := strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	if cleanName == "" || strings.Contains(cleanName, "/") || cleanName == "." || cleanName == ".." {
		return "", errors.New("nom de dossier invalide")
	}
	parentClean, err := CleanRelPath(relParent)
	if err != nil {
		return "", err
	}
	relTarget := cleanName
	if parentClean != "" {
		relTarget = parentClean + "/" + cleanName
	}
	remote, err := c.resolveRemote(relTarget)
	if err != nil {
		return "", err
	}
	if err := c.ensureInsideBase(remote); err != nil {
		return "", err
	}
	req := appendStr(nil, remote)
	req = appendU32(req, 0)
	typ, rest, err := c.roundTrip(fxpMkdir, req)
	if err != nil {
		return "", err
	}
	if typ == fxpStatus {
		if stErr := parseStatusErr(rest); stErr != nil {
			return "", stErr
		}
	}
	return relTarget, nil
}

func (c *Client) Rename(relPath, newName string) (string, error) {
	srcClean, err := CleanRelPath(relPath)
	if err != nil || srcClean == "" {
		return "", errors.New("chemin source invalide")
	}
	cleanNew := strings.TrimSpace(strings.ReplaceAll(newName, "\\", "/"))
	if cleanNew == "" || strings.Contains(cleanNew, "/") || cleanNew == "." || cleanNew == ".." {
		return "", errors.New("nouveau nom invalide")
	}
	dir := path.Dir(srcClean)
	dstRel := cleanNew
	if dir != "." && dir != "/" {
		dstRel = dir + "/" + cleanNew
	}
	if dstRel == srcClean {
		return dstRel, nil
	}
	srcRemote, err := c.resolveRemote(srcClean)
	if err != nil {
		return "", err
	}
	dstRemote, err := c.resolveRemote(dstRel)
	if err != nil {
		return "", err
	}
	if err := c.ensureInsideBase(srcRemote); err != nil {
		return "", err
	}
	if err := c.ensureInsideBase(dstRemote); err != nil {
		return "", err
	}
	req := appendStr(nil, srcRemote)
	req = appendStr(req, dstRemote)
	typ, rest, err := c.roundTrip(fxpRename, req)
	if err != nil {
		return "", err
	}
	if typ == fxpStatus {
		if stErr := parseStatusErr(rest); stErr != nil {
			return "", stErr
		}
	}
	return dstRel, nil
}

func (c *Client) RemoveFile(relPath string) error {
	clean, err := CleanRelPath(relPath)
	if err != nil || clean == "" {
		return errors.New("chemin fichier invalide")
	}
	remote, err := c.resolveRemote(clean)
	if err != nil {
		return err
	}
	if err := c.ensureInsideBase(remote); err != nil {
		return err
	}
	typ, rest, err := c.roundTrip(fxpRemove, appendStr(nil, remote))
	if err != nil {
		return err
	}
	if typ == fxpStatus {
		return parseStatusErr(rest)
	}
	return nil
}

func (c *Client) RemoveDirRecursive(relDir string) error {
	clean, err := CleanRelPath(relDir)
	if err != nil || clean == "" {
		return errors.New("impossible de supprimer la racine du montage SFTP")
	}
	return c.removeDirDepth(clean, 0)
}

func (c *Client) removeDirDepth(relDir string, depth int) error {
	if depth > 32 {
		return errors.New("profondeur maximale atteinte")
	}
	remote, err := c.resolveRemote(relDir)
	if err != nil {
		return err
	}
	if err := c.ensureInsideBase(remote); err != nil {
		return err
	}
	// Ne suit jamais un lien symbolique lors d'une suppression récursive
	if la, err := c.statRaw(remote, true); err == nil && la.IsLink {
		return c.RemoveFile(relDir)
	}
	entries, err := c.List(relDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir {
			if err := c.removeDirDepth(e.Path, depth+1); err != nil {
				return err
			}
		} else {
			if err := c.RemoveFile(e.Path); err != nil {
				return err
			}
		}
	}
	typ, rest, err := c.roundTrip(fxpRmdir, appendStr(nil, remote))
	if err != nil {
		return err
	}
	if typ == fxpStatus {
		return parseStatusErr(rest)
	}
	return nil
}
