package webdavmount

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Config décrit la connexion à un serveur WebDAV externe (Nextcloud, kDrive,
// Hetzner Storage Box, Koofr, autre instance Cloud…).
type Config struct {
	Endpoint      string
	BasePath      string
	Username      string
	Password      string
	SkipTLSVerify bool
}

// Entry représente un fichier ou un dossier distant sur WebDAV.
type Entry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	IsDir       bool   `json:"isDir"`
	Size        int64  `json:"size"`
	ModTime     int64  `json:"modTime"`
	ContentType string `json:"contentType,omitempty"`
}

// ListResult regroupe le contenu d'un dossier WebDAV.
type ListResult struct {
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
}

// Client implémente un client WebDAV RFC 4918 pur Go (stdlib uniquement).
type Client struct {
	cfg     Config
	baseURL *url.URL // endpoint + BasePath, sans slash final (ou "/" pour racine)
	http    *http.Client
}

// ValidateConfig contrôle et normalise les paramètres avant usage ou stockage.
func ValidateConfig(cfg Config) (Config, error) {
	cfg.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	cfg.Username = strings.TrimSpace(cfg.Username)

	u, err := url.Parse(cfg.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, errors.New("URL WebDAV invalide (http:// ou https:// requis)")
	}
	if u.User != nil {
		return Config{}, errors.New("l'URL WebDAV ne doit pas contenir d'identifiants intégrés")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return Config{}, errors.New("l'URL WebDAV ne doit pas contenir de paramètres (? ou #)")
	}

	bp, err := CleanRelPath(cfg.BasePath)
	if err != nil {
		return Config{}, fmt.Errorf("dossier racine invalide : %w", err)
	}
	cfg.BasePath = bp
	return cfg, nil
}

// CleanRelPath normalise un chemin relatif (sans / initial ni final, sans ..).
func CleanRelPath(raw string) (string, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if strings.ContainsRune(s, 0) {
		return "", errors.New("caractère nul interdit")
	}
	s = strings.Trim(s, "/")
	if s == "" {
		return "", nil
	}
	parts := strings.Split(s, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", errors.New("traversée de dossier interdite")
		}
		clean = append(clean, p)
	}
	return strings.Join(clean, "/"), nil
}

// ValidateEntryName vérifie un nom de fichier ou dossier (segment unique).
func ValidateEntryName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" || n == "." || n == ".." || len(n) > 255 {
		return "", errors.New("nom invalide")
	}
	if strings.ContainsAny(n, "/\\\x00\r\n") {
		return "", errors.New("caractères interdits dans le nom")
	}
	return n, nil
}

// New crée un client WebDAV avec protection anti-SSRF et anti-fuite d'identifiants.
func New(cfg Config) (*Client, error) {
	v, err := ValidateConfig(cfg)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(v.Endpoint)
	if err != nil {
		return nil, err
	}
	basePath := strings.TrimRight(base.Path, "/")
	if v.BasePath != "" {
		basePath = basePath + "/" + v.BasePath
	}
	base.Path = basePath
	base.RawPath = ""

	dialer := &net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return safeDialContext(ctx, dialer, network, addr)
		},
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: v.SkipTLSVerify, //nolint:gosec // opt-in explicite admin pour LAN auto-signé
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}

	httpClient := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("trop de redirections WebDAV")
			}
			// Interdit toute redirection vers un autre hôte ou schéma (empêche la fuite Basic Auth).
			orig := via[0].URL
			if !strings.EqualFold(req.URL.Scheme, orig.Scheme) || !strings.EqualFold(req.URL.Host, orig.Host) {
				return errors.New("redirection vers un hôte tiers refusée")
			}
			if v.Username != "" || v.Password != "" {
				req.SetBasicAuth(v.Username, v.Password)
			}
			return nil
		},
	}

	return &Client{
		cfg:     v,
		baseURL: base,
		http:    httpClient,
	}, nil
}

// safeDialContext bloque les adresses de métadonnées cloud (AWS/GCP/Azure/IMDS)
// tout en autorisant les adresses LAN/loopback utiles en auto-hébergement.
func safeDialContext(ctx context.Context, d *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("résolution DNS impossible pour %q", host)
	}
	var allowed []netip.Addr
	for _, ip := range ips {
		ip = ip.Unmap()
		if isBlockedIP(ip) {
			return nil, errors.New("adresse réseau réservée bloquée (protection anti-SSRF)")
		}
		allowed = append(allowed, ip)
	}
	var lastErr error
	for _, ip := range allowed {
		conn, derr := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	return nil, lastErr
}

func isBlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	// Link-local IPv4 (169.254.0.0/16 — IMDS cloud) & IPv6 (fe80::/10)
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	// AWS IPv6 IMDS fd00:ec2::254
	if ip.Is6() && ip.String() == "fd00:ec2::254" {
		return true
	}
	return false
}

// buildURL construit l'URL distante encodée segment par segment.
func (c *Client) buildURL(relPath string, trailingSlash bool) (*url.URL, error) {
	clean, err := CleanRelPath(relPath)
	if err != nil {
		return nil, err
	}
	u := *c.baseURL
	fullDecoded := strings.TrimRight(c.baseURL.Path, "/")
	if clean != "" {
		fullDecoded = fullDecoded + "/" + clean
	}
	if fullDecoded == "" {
		fullDecoded = "/"
	}
	encoded := encodePathSegments(fullDecoded)
	if trailingSlash && !strings.HasSuffix(encoded, "/") {
		encoded += "/"
		fullDecoded += "/"
	}
	u.Path = fullDecoded
	u.RawPath = encoded
	return &u, nil
}

func encodePathSegments(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	trailing := strings.HasSuffix(p, "/")
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return "/"
	}
	segs := strings.Split(trimmed, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	out := "/" + strings.Join(segs, "/")
	if trailing {
		out += "/"
	}
	return out
}

func (c *Client) newRequest(ctx context.Context, method string, target *url.URL, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, err
	}
	if target.RawPath != "" {
		req.URL.RawPath = target.RawPath
	}
	if c.cfg.Username != "" || c.cfg.Password != "" {
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	}
	req.Header.Set("User-Agent", "Cloud-WebDAV-Client/1.0")
	return req, nil
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:">
  <d:prop>
    <d:resourcetype/>
    <d:getcontentlength/>
    <d:getlastmodified/>
    <d:getcontenttype/>
    <d:displayname/>
  </d:prop>
</d:propfind>`

// Test vérifie que l'endpoint WebDAV, les identifiants et le dossier racine sont accessibles.
func (c *Client) Test(ctx context.Context) error {
	target, err := c.buildURL("", true)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, "PROPFIND", target, strings.NewReader(propfindBody))
	if err != nil {
		return err
	}
	req.Header.Set("Depth", "0")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("connexion WebDAV impossible : %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))

	switch resp.StatusCode {
	case http.StatusMultiStatus, http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return errors.New("authentification WebDAV refusée (identifiant ou mot de passe incorrect)")
	case http.StatusForbidden:
		return errors.New("accès refusé par le serveur WebDAV (403)")
	case http.StatusNotFound:
		return errors.New("dossier racine introuvable sur le serveur WebDAV (404)")
	case http.StatusMethodNotAllowed:
		return errors.New("le serveur cible ne supporte pas WebDAV PROPFIND (405)")
	default:
		return fmt.Errorf("le serveur WebDAV a répondu HTTP %d", resp.StatusCode)
	}
}

// List retourne les entrées (dossiers puis fichiers) du dossier relatif demandé.
func (c *Client) List(ctx context.Context, relDir string) (ListResult, error) {
	cleanDir, err := CleanRelPath(relDir)
	if err != nil {
		return ListResult{}, err
	}
	target, err := c.buildURL(cleanDir, true)
	if err != nil {
		return ListResult{}, err
	}
	req, err := c.newRequest(ctx, "PROPFIND", target, strings.NewReader(propfindBody))
	if err != nil {
		return ListResult{}, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")

	resp, err := c.http.Do(req)
	if err != nil {
		return ListResult{}, fmt.Errorf("lecture WebDAV impossible : %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusMultiStatus && resp.StatusCode != http.StatusOK {
		return ListResult{}, statusError(resp.StatusCode, "lecture du dossier")
	}

	// Limite raisonnable sur la réponse XML (16 Mo) pour éviter tout OOM face à un serveur malveillant.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return ListResult{}, fmt.Errorf("lecture XML WebDAV impossible : %w", err)
	}

	davResponses, err := parseMultistatus(raw)
	if err != nil {
		return ListResult{}, fmt.Errorf("réponse XML WebDAV invalide : %w", err)
	}

	baseDecoded := strings.TrimRight(c.baseURL.Path, "/")
	dirFullDecoded := baseDecoded
	if cleanDir != "" {
		dirFullDecoded = baseDecoded + "/" + cleanDir
	}
	dirFullNorm := normDAVPath(dirFullDecoded)
	baseNorm := normDAVPath(baseDecoded)

	entries := make([]Entry, 0, len(davResponses))
	seen := make(map[string]struct{}, len(davResponses))

	for _, dr := range davResponses {
		itemDecoded, ok := decodeHrefPath(dr.Href)
		if !ok {
			continue
		}
		itemNorm := normDAVPath(itemDecoded)
		// Exclut le dossier courant lui-même (toujours renvoyé en Depth: 1).
		if itemNorm == dirFullNorm {
			continue
		}
		// Confinement strict sous le dossier demandé.
		prefix := dirFullNorm
		if prefix != "/" {
			prefix += "/"
		}
		if !strings.HasPrefix(itemNorm, prefix) {
			continue
		}
		childRelFromDir := strings.TrimPrefix(itemNorm, prefix)
		childRelFromDir = strings.Trim(childRelFromDir, "/")
		// Ne garde que les enfants directs (Depth: 1).
		if childRelFromDir == "" || strings.Contains(childRelFromDir, "/") {
			continue
		}
		if childRelFromDir == "." || childRelFromDir == ".." {
			continue
		}

		// Calcule le chemin relatif à la racine du montage.
		var relFromBase string
		if baseNorm == "/" {
			relFromBase = strings.TrimPrefix(itemNorm, "/")
		} else if strings.HasPrefix(itemNorm, baseNorm+"/") {
			relFromBase = strings.TrimPrefix(itemNorm, baseNorm+"/")
		} else {
			continue
		}
		relFromBase, err = CleanRelPath(relFromBase)
		if err != nil || relFromBase == "" {
			continue
		}
		if _, dup := seen[relFromBase]; dup {
			continue
		}
		seen[relFromBase] = struct{}{}

		isDir := dr.IsDir || strings.HasSuffix(dr.Href, "/")
		size := dr.Size
		if isDir {
			size = 0
		}
		entries = append(entries, Entry{
			Name:        childRelFromDir,
			Path:        relFromBase,
			IsDir:       isDir,
			Size:        size,
			ModTime:     dr.ModTime,
			ContentType: dr.ContentType,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	return ListResult{Path: cleanDir, Entries: entries}, nil
}

// Get ouvre le flux d'un fichier distant (avec support natif HTTP Range).
// L'appelant doit fermer resp.Body.
func (c *Client) Get(ctx context.Context, relPath string, rangeHeader string) (*http.Response, error) {
	clean, err := CleanRelPath(relPath)
	if err != nil || clean == "" {
		return nil, errors.New("chemin de fichier invalide")
	}
	target, err := c.buildURL(clean, false)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("téléchargement WebDAV impossible : %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		code := resp.StatusCode
		resp.Body.Close()
		return nil, statusError(code, "téléchargement")
	}
	return resp, nil
}

// Put envoie un fichier en streaming pur vers le serveur WebDAV.
func (c *Client) Put(ctx context.Context, relPath string, body io.Reader, size int64, contentType string) error {
	clean, err := CleanRelPath(relPath)
	if err != nil || clean == "" {
		return errors.New("chemin de destination invalide")
	}
	target, err := c.buildURL(clean, false)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, http.MethodPut, target, body)
	if err != nil {
		return err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("envoi WebDAV impossible : %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return statusError(resp.StatusCode, "envoi du fichier")
	}
	return nil
}

// Mkdir crée un nouveau dossier distant via MKCOL.
func (c *Client) Mkdir(ctx context.Context, relDir, name string) (string, error) {
	cleanDir, err := CleanRelPath(relDir)
	if err != nil {
		return "", err
	}
	validName, err := ValidateEntryName(name)
	if err != nil {
		return "", err
	}
	newRel := validName
	if cleanDir != "" {
		newRel = cleanDir + "/" + validName
	}
	target, err := c.buildURL(newRel, true)
	if err != nil {
		return "", err
	}
	req, err := c.newRequest(ctx, "MKCOL", target, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("création du dossier WebDAV impossible : %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))

	if resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusConflict {
		return "", errors.New("ce dossier existe déjà ou le parent est introuvable")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", statusError(resp.StatusCode, "création du dossier")
	}
	return newRel, nil
}

// Rename renomme un fichier ou dossier dans son dossier parent via MOVE (Overwrite: F).
func (c *Client) Rename(ctx context.Context, relPath, newName string, isDir bool) (string, error) {
	clean, err := CleanRelPath(relPath)
	if err != nil || clean == "" {
		return "", errors.New("chemin source invalide")
	}
	validName, err := ValidateEntryName(newName)
	if err != nil {
		return "", err
	}
	parent := path.Dir(clean)
	if parent == "." || parent == "/" {
		parent = ""
	}
	newRel := validName
	if parent != "" {
		newRel = parent + "/" + validName
	}
	if newRel == clean {
		return newRel, nil
	}

	srcURL, err := c.buildURL(clean, isDir)
	if err != nil {
		return "", err
	}
	dstURL, err := c.buildURL(newRel, isDir)
	if err != nil {
		return "", err
	}

	req, err := c.newRequest(ctx, "MOVE", srcURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Destination", dstURL.String())
	req.Header.Set("Overwrite", "F")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("renommage WebDAV impossible : %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))

	if resp.StatusCode == http.StatusPreconditionFailed {
		return "", errors.New("un élément portant ce nom existe déjà")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", statusError(resp.StatusCode, "renommage")
	}
	return newRel, nil
}

// Delete supprime un fichier ou un dossier (récursivement selon RFC 4918).
func (c *Client) Delete(ctx context.Context, relPath string, isDir bool) error {
	clean, err := CleanRelPath(relPath)
	if err != nil || clean == "" {
		return errors.New("impossible de supprimer la racine du montage")
	}
	target, err := c.buildURL(clean, isDir)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, http.MethodDelete, target, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("suppression WebDAV impossible : %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return statusError(resp.StatusCode, "suppression")
	}
	return nil
}

func statusError(code int, action string) error {
	switch code {
	case http.StatusUnauthorized:
		return fmt.Errorf("%s : authentification WebDAV refusée (401)", action)
	case http.StatusForbidden:
		return fmt.Errorf("%s : accès refusé (403)", action)
	case http.StatusNotFound:
		return fmt.Errorf("%s : introuvable (404)", action)
	case http.StatusInsufficientStorage:
		return fmt.Errorf("%s : espace insuffisant sur le serveur WebDAV (507)", action)
	default:
		return fmt.Errorf("%s : erreur serveur WebDAV (HTTP %d)", action, code)
	}
}

/* ---------- Décodeur XML multistatus agnostique au préfixe ---------- */

type davResponse struct {
	Href        string
	IsDir       bool
	Size        int64
	ModTime     int64
	ContentType string
}

// parseMultistatus lit une réponse WebDAV 207 Multi-Status quel que soit le
// préfixe XML utilisé par le serveur (D:, d:, dav:, namespace par défaut…).
func parseMultistatus(raw []byte) ([]davResponse, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out []davResponse

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || !strings.EqualFold(se.Name.Local, "response") {
			continue
		}
		dr, err := decodeResponseElem(dec)
		if err != nil {
			return nil, err
		}
		if dr.Href != "" {
			out = append(out, dr)
		}
	}
	return out, nil
}

func decodeResponseElem(dec *xml.Decoder) (davResponse, error) {
	var dr davResponse
	var haveGoodProp bool

	for {
		tok, err := dec.Token()
		if err != nil {
			return davResponse{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(t.Name.Local) {
			case "href":
				var href string
				if err := dec.DecodeElement(&href, &t); err != nil {
					return davResponse{}, err
				}
				if dr.Href == "" {
					dr.Href = strings.TrimSpace(href)
				}
			case "propstat":
				ps, ok, err := decodePropstatElem(dec)
				if err != nil {
					return davResponse{}, err
				}
				// Ne garde que les propriétés issues d'un propstat 2xx.
				if ok && (!haveGoodProp || ps.IsDir || ps.Size > 0 || ps.ModTime > 0) {
					if ps.IsDir {
						dr.IsDir = true
					}
					if ps.Size > 0 {
						dr.Size = ps.Size
					}
					if ps.ModTime > 0 {
						dr.ModTime = ps.ModTime
					}
					if ps.ContentType != "" {
						dr.ContentType = ps.ContentType
					}
					haveGoodProp = true
				}
			default:
				if err := dec.Skip(); err != nil {
					return davResponse{}, err
				}
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "response") {
				return dr, nil
			}
		}
	}
}

func decodePropstatElem(dec *xml.Decoder) (davResponse, bool, error) {
	var ps davResponse
	statusOK := true
	sawStatus := false

	for {
		tok, err := dec.Token()
		if err != nil {
			return davResponse{}, false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(t.Name.Local) {
			case "status":
				var s string
				if err := dec.DecodeElement(&s, &t); err != nil {
					return davResponse{}, false, err
				}
				sawStatus = true
				statusOK = strings.Contains(s, " 200") || strings.Contains(s, " 2")
			case "prop":
				if err := decodePropElem(dec, &ps); err != nil {
					return davResponse{}, false, err
				}
			default:
				if err := dec.Skip(); err != nil {
					return davResponse{}, false, err
				}
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "propstat") {
				return ps, !sawStatus || statusOK, nil
			}
		}
	}
}

func decodePropElem(dec *xml.Decoder, ps *davResponse) error {
	for {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(t.Name.Local) {
			case "resourcetype":
				isCol, err := decodeResourceType(dec)
				if err != nil {
					return err
				}
				if isCol {
					ps.IsDir = true
				}
			case "getcontentlength":
				var s string
				if err := dec.DecodeElement(&s, &t); err != nil {
					return err
				}
				if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && n >= 0 {
					ps.Size = n
				}
			case "getlastmodified":
				var s string
				if err := dec.DecodeElement(&s, &t); err != nil {
					return err
				}
				if ts := parseDAVTime(strings.TrimSpace(s)); ts > 0 {
					ps.ModTime = ts
				}
			case "getcontenttype":
				var s string
				if err := dec.DecodeElement(&s, &t); err != nil {
					return err
				}
				ps.ContentType = strings.TrimSpace(s)
			default:
				if err := dec.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "prop") {
				return nil
			}
		}
	}
}

func decodeResourceType(dec *xml.Decoder) (bool, error) {
	isCol := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if strings.EqualFold(t.Name.Local, "collection") {
				isCol = true
			}
			if err := dec.Skip(); err != nil {
				return false, err
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "resourcetype") {
				return isCol, nil
			}
		}
	}
}

func parseDAVTime(s string) int64 {
	if s == "" {
		return 0
	}
	for _, layout := range []string{
		http.TimeFormat,
		time.RFC1123,
		time.RFC1123Z,
		time.RFC3339,
		time.RFC3339Nano,
		time.RFC850,
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func decodeHrefPath(href string) (string, bool) {
	u, err := url.Parse(href)
	if err != nil {
		return "", false
	}
	raw := u.EscapedPath()
	if raw == "" {
		raw = u.Path
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		decoded = u.Path
	}
	return decoded, true
}

func normDAVPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == "" {
		return "/"
	}
	return cleaned
}
