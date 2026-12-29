package s3mount

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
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

const (
	multipartChunkSize = 16 << 20 // 16 Mo par partie
)

// Config décrit la connexion à un bucket S3 compatible (RustFS, MinIO, Garage, R2, B2, AWS…).
type Config struct {
	Endpoint      string
	Bucket        string
	Region        string
	Prefix        string
	AccessKey     string
	SecretKey     string
	PathStyle     bool
	SkipTLSVerify bool
}

type FolderItem struct {
	Name   string `json:"name"`
	Prefix string `json:"prefix"`
}

type ObjectItem struct {
	Name         string `json:"name"`
	Key          string `json:"key"`
	Size         int64  `json:"size"`
	LastModified int64  `json:"lastModified"`
	ETag         string `json:"etag"`
}

type ListResult struct {
	Prefix  string       `json:"prefix"`
	Folders []FolderItem `json:"folders"`
	Objects []ObjectItem `json:"objects"`
}

type Client struct {
	cfg     Config
	baseURL *url.URL
	http    *http.Client
}

// ValidateConfig vérifie les paramètres S3 avant utilisation ou stockage.
func ValidateConfig(cfg Config) (Config, error) {
	cfg.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Region = strings.TrimSpace(cfg.Region)
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	cfg.AccessKey = strings.TrimSpace(cfg.AccessKey)
	cfg.Prefix = CleanPrefix(cfg.Prefix)

	u, err := url.Parse(cfg.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, errors.New("endpoint S3 invalide (http:// ou https:// requis)")
	}
	if u.User != nil {
		return Config{}, errors.New("l'endpoint ne doit pas contenir d'identifiants intégrés")
	}
	if cfg.Bucket == "" || len(cfg.Bucket) > 128 || strings.ContainsAny(cfg.Bucket, "/\\ \t\r\n") {
		return Config{}, errors.New("nom de bucket S3 invalide")
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return Config{}, errors.New("Access Key et Secret Key requises")
	}
	return cfg, nil
}

// CleanPrefix normalise un préfixe relatif (sans / initial, avec / final s'il n'est pas vide, sans ..).
func CleanPrefix(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	s = strings.Trim(s, "/")
	if s == "" {
		return ""
	}
	parts := strings.Split(s, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			continue
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		return ""
	}
	return strings.Join(clean, "/") + "/"
}

// CleanKey normalise une clé d'objet relative (sans / initial, sans .. ni caractère de contrôle).
func CleanKey(raw string) (string, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	s = strings.TrimPrefix(s, "/")
	if s == "" || strings.HasSuffix(s, "/") {
		return "", errors.New("clé d'objet invalide")
	}
	for _, r := range s {
		if r == 0 || r < 32 || r == 127 {
			return "", errors.New("caractères de contrôle interdits dans la clé")
		}
	}
	parts := strings.Split(s, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return "", errors.New("chemin S3 invalide")
		}
	}
	return strings.Join(parts, "/"), nil
}

func isMetadataBlockedIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	// Bloque uniquement les plages link-local & métadonnées cloud (AWS/GCP/Azure/OpenStack),
	// tout en autorisant les réseaux privés LAN / Docker (RustFS, MinIO, Garage).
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

func newSafeTransport(skipTLS bool) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return &http.Transport{
		Proxy: nil, // pas de proxy surprise
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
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
			// Connexion directe sur la première IP validée (anti DNS rebinding)
			target := net.JoinHostPort(ips[0].Unmap().String(), port)
			return dialer.DialContext(ctx, network, target)
		},
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: skipTLS, // uniquement si coché explicitement par l'admin
		},
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
	}
}

func NewClient(cfg Config) (*Client, error) {
	valid, err := ValidateConfig(cfg)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(valid.Endpoint)
	if err != nil {
		return nil, err
	}
	return &Client{
		cfg:     valid,
		baseURL: u,
		http: &http.Client{
			Transport: newSafeTransport(valid.SkipTLSVerify),
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("redirections S3 désactivées par sécurité")
			},
		},
	}, nil
}

/* ---------- Signature AWS SigV4 (100% stdlib Go) ---------- */

func s3EncodeSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func s3EncodePath(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = s3EncodeSegment(part)
	}
	out := strings.Join(parts, "/")
	if !strings.HasPrefix(out, "/") {
		out = "/" + out
	}
	return out
}

func s3CanonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	type kv struct{ k, v string }
	pairs := make([]kv, 0, len(q))
	for k, vals := range q {
		ek := s3EncodeSegment(k)
		if len(vals) == 0 {
			pairs = append(pairs, kv{ek, ""})
			continue
		}
		for _, v := range vals {
			pairs = append(pairs, kv{ek, s3EncodeSegment(v)})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].k == pairs[j].k {
			return pairs[i].v < pairs[j].v
		}
		return pairs[i].k < pairs[j].k
	})
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = p.k + "=" + p.v
	}
	return strings.Join(parts, "&")
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (c *Client) objectEndpoint(fullKey string, query url.Values) (reqURL string, hostHeader string, canonicalURI string, canonicalQuery string) {
	u := *c.baseURL
	basePath := strings.TrimRight(u.Path, "/")
	if c.cfg.PathStyle {
		rawPath := basePath + "/" + c.cfg.Bucket
		if fullKey != "" {
			rawPath += "/" + fullKey
		}
		canonicalURI = s3EncodePath(rawPath)
		hostHeader = u.Host
	} else {
		rawPath := basePath + "/" + fullKey
		canonicalURI = s3EncodePath(rawPath)
		hostHeader = c.cfg.Bucket + "." + u.Host
		u.Host = hostHeader
	}
	// Supprime le port par défaut (:443 en HTTPS, :80 en HTTP) pour correspondre au Host vu par les serveurs S3 / proxies
	if u.Scheme == "https" {
		hostHeader = strings.TrimSuffix(hostHeader, ":443")
	} else if u.Scheme == "http" {
		hostHeader = strings.TrimSuffix(hostHeader, ":80")
	}
	canonicalQuery = s3CanonicalQuery(query)
	reqURL = u.Scheme + "://" + u.Host + canonicalURI
	if canonicalQuery != "" {
		reqURL += "?" + canonicalQuery
	}
	return reqURL, hostHeader, canonicalURI, canonicalQuery
}

func (c *Client) newSignedRequest(ctx context.Context, method, fullKey string, query url.Values, body io.Reader, contentLength int64, payloadHash string, extraHeaders map[string]string) (*http.Request, error) {
	return c.newSignedRequestAt(ctx, method, fullKey, query, body, contentLength, payloadHash, extraHeaders, time.Now().UTC())
}

func (c *Client) newSignedRequestAt(ctx context.Context, method, fullKey string, query url.Values, body io.Reader, contentLength int64, payloadHash string, extraHeaders map[string]string, now time.Time) (*http.Request, error) {
	reqURL, hostHeader, canonicalURI, canonicalQuery := c.objectEndpoint(fullKey, query)
	req, err := http.NewRequestWithContext(ctx, method, reqURL, body)
	if err != nil {
		return nil, err
	}
	// RawPath préserve exactement canonicalURI sur la ligne HTTP (y compris %28/%29/%5B/%5D/%2B
	// et accents UTF-8 exigés par AWS SigV4) tout en conservant Scheme://Host dans req.URL.String().
	req.URL.RawPath = canonicalURI
	req.URL.RawQuery = canonicalQuery
	req.Host = hostHeader
	if contentLength >= 0 {
		req.ContentLength = contentLength
	}
	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	if payloadHash == "" {
		payloadHash = "UNSIGNED-PAYLOAD"
	}

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	for k, v := range extraHeaders {
		if v != "" {
			req.Header.Set(k, v)
		}
	}

	// En-têtes canoniques signés (triés en minuscules)
	signedMap := map[string]string{
		"host":                 hostHeader,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	for k, v := range extraHeaders {
		if v != "" {
			lk := strings.ToLower(strings.TrimSpace(k))
			if strings.HasPrefix(lk, "x-amz-") || lk == "content-type" || lk == "range" {
				signedMap[lk] = strings.TrimSpace(v)
			}
		}
	}
	keys := make([]string, 0, len(signedMap))
	for k := range signedMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var canonHeaders strings.Builder
	for _, k := range keys {
		canonHeaders.WriteString(k)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(signedMap[k])
		canonHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(keys, ";")

	canonicalReq := strings.Join([]string{
		method,
		canonicalURI,
		canonicalQuery,
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, c.cfg.Region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalReq)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+c.cfg.SecretKey), dateStamp)
	kRegion := hmacSHA256(kDate, c.cfg.Region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.cfg.AccessKey, scope, signedHeaders, sig)
	req.Header.Set("Authorization", authHeader)
	return req, nil
}

func (c *Client) fullKey(rel string) string {
	if c.cfg.Prefix == "" {
		return rel
	}
	return c.cfg.Prefix + rel
}

func (c *Client) stripMountPrefix(full string) string {
	if c.cfg.Prefix == "" {
		return full
	}
	return strings.TrimPrefix(full, c.cfg.Prefix)
}

func parseS3Error(status int, body []byte) error {
	var xmlErr struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	if err := xml.Unmarshal(body, &xmlErr); err == nil && (xmlErr.Code != "" || xmlErr.Message != "") {
		if xmlErr.Message != "" {
			return fmt.Errorf("S3 (%d %s): %s", status, xmlErr.Code, xmlErr.Message)
		}
		return fmt.Errorf("S3 (%d %s)", status, xmlErr.Code)
	}
	return fmt.Errorf("S3 HTTP %d", status)
}

/* ---------- Opérations S3 ---------- */

type listBucketResult struct {
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
	Contents              []struct {
		Key          string `xml:"Key"`
		LastModified string `xml:"LastModified"`
		ETag         string `xml:"ETag"`
		Size         int64  `xml:"Size"`
	} `xml:"Contents"`
	CommonPrefixes []struct {
		Prefix string `xml:"Prefix"`
	} `xml:"CommonPrefixes"`
}

func (c *Client) TestConnection(ctx context.Context) error {
	q := url.Values{
		"list-type": {"2"},
		"max-keys":  {"1"},
	}
	if c.cfg.Prefix != "" {
		q.Set("prefix", c.cfg.Prefix)
	}
	req, err := c.newSignedRequest(ctx, http.MethodGet, "", q, nil, 0, sha256Hex(nil), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return parseS3Error(resp.StatusCode, b)
	}
	return nil
}

func (c *Client) List(ctx context.Context, relPrefix string) (ListResult, error) {
	rel := CleanPrefix(relPrefix)
	fullPref := c.fullKey(rel)

	out := ListResult{
		Prefix:  rel,
		Folders: []FolderItem{},
		Objects: []ObjectItem{},
	}
	seenFolders := map[string]bool{}
	var contToken string

	for page := 0; page < 20; page++ {
		q := url.Values{
			"list-type": {"2"},
			"delimiter": {"/"},
			"max-keys":  {"1000"},
		}
		if fullPref != "" {
			q.Set("prefix", fullPref)
		}
		if contToken != "" {
			q.Set("continuation-token", contToken)
		}
		req, err := c.newSignedRequest(ctx, http.MethodGet, "", q, nil, 0, sha256Hex(nil), nil)
		if err != nil {
			return ListResult{}, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return ListResult{}, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if readErr != nil {
			return ListResult{}, readErr
		}
		if resp.StatusCode >= 300 {
			return ListResult{}, parseS3Error(resp.StatusCode, body)
		}
		var parsed listBucketResult
		if err := xml.Unmarshal(body, &parsed); err != nil {
			return ListResult{}, fmt.Errorf("réponse XML S3 invalide: %w", err)
		}
		for _, cp := range parsed.CommonPrefixes {
			subRel := c.stripMountPrefix(cp.Prefix)
			name := strings.TrimSuffix(strings.TrimPrefix(subRel, rel), "/")
			if name == "" || seenFolders[subRel] {
				continue
			}
			seenFolders[subRel] = true
			out.Folders = append(out.Folders, FolderItem{
				Name:   name,
				Prefix: subRel,
			})
		}
		for _, obj := range parsed.Contents {
			if obj.Key == fullPref || strings.HasSuffix(obj.Key, "/") {
				continue
			}
			objRel := c.stripMountPrefix(obj.Key)
			name := strings.TrimPrefix(objRel, rel)
			if name == "" || strings.Contains(name, "/") {
				continue
			}
			var mod int64
			if t, err := time.Parse(time.RFC3339, obj.LastModified); err == nil {
				mod = t.Unix()
			} else if t, err := time.Parse(time.RFC3339Nano, obj.LastModified); err == nil {
				mod = t.Unix()
			}
			out.Objects = append(out.Objects, ObjectItem{
				Name:         name,
				Key:          objRel,
				Size:         obj.Size,
				LastModified: mod,
				ETag:         strings.Trim(obj.ETag, `"`),
			})
		}
		if !parsed.IsTruncated || parsed.NextContinuationToken == "" {
			break
		}
		contToken = parsed.NextContinuationToken
	}

	sort.Slice(out.Folders, func(i, j int) bool {
		return strings.ToLower(out.Folders[i].Name) < strings.ToLower(out.Folders[j].Name)
	})
	sort.Slice(out.Objects, func(i, j int) bool {
		return strings.ToLower(out.Objects[i].Name) < strings.ToLower(out.Objects[j].Name)
	})
	return out, nil
}

// ListAll retourne récursivement tous les objets sous relPrefix en un minimum
// de requêtes S3 ListObjectsV2 (sans delimiter), idéal pour la synchronisation.
func (c *Client) ListAll(ctx context.Context, relPrefix string) ([]ObjectItem, error) {
	rel := CleanPrefix(relPrefix)
	fullPref := c.fullKey(rel)

	var out []ObjectItem
	var contToken string

	for page := 0; page < 50; page++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		q := url.Values{
			"list-type": {"2"},
			"max-keys":  {"1000"},
		}
		if fullPref != "" {
			q.Set("prefix", fullPref)
		}
		if contToken != "" {
			q.Set("continuation-token", contToken)
		}
		req, err := c.newSignedRequest(ctx, http.MethodGet, "", q, nil, 0, sha256Hex(nil), nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode >= 300 {
			return nil, parseS3Error(resp.StatusCode, body)
		}
		var parsed listBucketResult
		if err := xml.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("réponse XML S3 invalide: %w", err)
		}
		for _, obj := range parsed.Contents {
			if obj.Key == fullPref || strings.HasSuffix(obj.Key, "/") {
				continue
			}
			objRel := c.stripMountPrefix(obj.Key)
			if objRel == "" {
				continue
			}
			var mod int64
			if t, err := time.Parse(time.RFC3339, obj.LastModified); err == nil {
				mod = t.Unix()
			} else if t, err := time.Parse(time.RFC3339Nano, obj.LastModified); err == nil {
				mod = t.Unix()
			}
			out = append(out, ObjectItem{
				Name:         path.Base(objRel),
				Key:          objRel,
				Size:         obj.Size,
				LastModified: mod,
				ETag:         strings.Trim(obj.ETag, `"`),
			})
		}
		if !parsed.IsTruncated || parsed.NextContinuationToken == "" {
			break
		}
		contToken = parsed.NextContinuationToken
	}
	return out, nil
}

func (c *Client) GetObject(ctx context.Context, relKey string, rangeHeader, ifNoneMatch string) (*http.Response, error) {
	clean, err := CleanKey(relKey)
	if err != nil {
		return nil, err
	}
	extra := map[string]string{}
	if rangeHeader != "" {
		extra["Range"] = rangeHeader
	}
	if ifNoneMatch != "" {
		extra["If-None-Match"] = ifNoneMatch
	}
	req, err := c.newSignedRequest(ctx, http.MethodGet, c.fullKey(clean), nil, nil, 0, sha256Hex(nil), extra)
	if err != nil {
		return nil, err
	}
	return c.http.Do(req)
}

func (c *Client) PutObject(ctx context.Context, relKey string, r io.Reader, contentLength int64, contentType string) error {
	clean, err := CleanKey(relKey)
	if err != nil {
		return err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	// Si taille inconnue ou > 16 Mo → upload multipart en flux (mémoire bornée à ~16 Mo, chaque partie signée SHA-256)
	if contentLength < 0 || contentLength > multipartChunkSize {
		return c.putMultipart(ctx, c.fullKey(clean), r, contentType)
	}
	data, err := io.ReadAll(io.LimitReader(r, multipartChunkSize+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > multipartChunkSize {
		return c.putMultipart(ctx, c.fullKey(clean), io.MultiReader(bytes.NewReader(data), r), contentType)
	}
	req, err := c.newSignedRequest(ctx, http.MethodPut, c.fullKey(clean), nil, bytes.NewReader(data), int64(len(data)), sha256Hex(data), map[string]string{
		"Content-Type": contentType,
	})
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return parseS3Error(resp.StatusCode, b)
	}
	return nil
}

func (c *Client) putMultipart(ctx context.Context, fullKey string, r io.Reader, contentType string) error {
	// Lit le premier bloc : si tout tient en un seul morceau, un simple PUT suffit (évite l'overhead multipart sur petits fichiers chunked)
	buf := make([]byte, multipartChunkSize)
	n, readErr := io.ReadFull(r, buf)
	if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
		chunk := buf[:n]
		req, err := c.newSignedRequest(ctx, http.MethodPut, fullKey, nil, bytes.NewReader(chunk), int64(len(chunk)), sha256Hex(chunk), map[string]string{
			"Content-Type": contentType,
		})
		if err != nil {
			return err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return parseS3Error(resp.StatusCode, b)
		}
		return nil
	}
	if readErr != nil {
		return readErr
	}

	// Initie le multipart upload
	initReq, err := c.newSignedRequest(ctx, http.MethodPost, fullKey, url.Values{"uploads": {""}}, nil, 0, sha256Hex(nil), map[string]string{
		"Content-Type": contentType,
	})
	if err != nil {
		return err
	}
	initResp, err := c.http.Do(initReq)
	if err != nil {
		return err
	}
	initBody, _ := io.ReadAll(io.LimitReader(initResp.Body, 64*1024))
	initResp.Body.Close()
	if initResp.StatusCode >= 300 {
		return parseS3Error(initResp.StatusCode, initBody)
	}
	var initXML struct {
		UploadId string `xml:"UploadId"`
	}
	if err := xml.Unmarshal(initBody, &initXML); err != nil || initXML.UploadId == "" {
		return errors.New("initialisation multipart S3 invalide")
	}
	uploadID := initXML.UploadId

	abort := func() {
		aReq, err := c.newSignedRequest(context.Background(), http.MethodDelete, fullKey, url.Values{"uploadId": {uploadID}}, nil, 0, sha256Hex(nil), nil)
		if err == nil {
			if aResp, err := c.http.Do(aReq); err == nil {
				aResp.Body.Close()
			}
		}
	}

	type completedPart struct {
		PartNumber int    `xml:"PartNumber"`
		ETag       string `xml:"ETag"`
	}
	var parts []completedPart

	uploadPart := func(partNum int, data []byte) error {
		q := url.Values{
			"partNumber": {strconv.Itoa(partNum)},
			"uploadId":   {uploadID},
		}
		pReq, err := c.newSignedRequest(ctx, http.MethodPut, fullKey, q, bytes.NewReader(data), int64(len(data)), sha256Hex(data), nil)
		if err != nil {
			return err
		}
		pResp, err := c.http.Do(pReq)
		if err != nil {
			return err
		}
		defer pResp.Body.Close()
		if pResp.StatusCode >= 300 {
			b, _ := io.ReadAll(io.LimitReader(pResp.Body, 4096))
			return parseS3Error(pResp.StatusCode, b)
		}
		etag := pResp.Header.Get("ETag")
		parts = append(parts, completedPart{PartNumber: partNum, ETag: etag})
		return nil
	}

	// Partie 1 (déjà lue)
	if err := uploadPart(1, buf[:n]); err != nil {
		abort()
		return err
	}

	// Parties suivantes
	for partNum := 2; ; partNum++ {
		if partNum > 10000 {
			abort()
			return errors.New("limite de 10000 parties S3 dépassée")
		}
		m, err := io.ReadFull(r, buf)
		if m > 0 {
			if uErr := uploadPart(partNum, buf[:m]); uErr != nil {
				abort()
				return uErr
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			abort()
			return err
		}
	}

	// Finalisation
	type completePayload struct {
		XMLName xml.Name        `xml:"CompleteMultipartUpload"`
		Parts   []completedPart `xml:"Part"`
	}
	xmlBytes, err := xml.Marshal(completePayload{Parts: parts})
	if err != nil {
		abort()
		return err
	}
	compReq, err := c.newSignedRequest(ctx, http.MethodPost, fullKey, url.Values{"uploadId": {uploadID}}, bytes.NewReader(xmlBytes), int64(len(xmlBytes)), sha256Hex(xmlBytes), map[string]string{
		"Content-Type": "application/xml",
	})
	if err != nil {
		abort()
		return err
	}
	compResp, err := c.http.Do(compReq)
	if err != nil {
		abort()
		return err
	}
	defer compResp.Body.Close()
	if compResp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(compResp.Body, 4096))
		return parseS3Error(compResp.StatusCode, b)
	}
	return nil
}

func (c *Client) CreateFolder(ctx context.Context, relPrefix, name string) (string, error) {
	cleanName := strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	if cleanName == "" || strings.Contains(cleanName, "/") || cleanName == "." || cleanName == ".." {
		return "", errors.New("nom de dossier invalide")
	}
	target := CleanPrefix(relPrefix) + cleanName + "/"
	req, err := c.newSignedRequest(ctx, http.MethodPut, c.fullKey(target), nil, bytes.NewReader(nil), 0, sha256Hex(nil), map[string]string{
		"Content-Type": "application/x-directory",
	})
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", parseS3Error(resp.StatusCode, b)
	}
	return target, nil
}

func (c *Client) DeleteObject(ctx context.Context, relKey string) error {
	clean, err := CleanKey(relKey)
	if err != nil {
		return err
	}
	return c.deleteRawKey(ctx, c.fullKey(clean))
}

func (c *Client) deleteRawKey(ctx context.Context, fullKey string) error {
	req, err := c.newSignedRequest(ctx, http.MethodDelete, fullKey, nil, nil, 0, sha256Hex(nil), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotFound {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return parseS3Error(resp.StatusCode, b)
	}
	return nil
}

func (c *Client) DeletePrefix(ctx context.Context, relPrefix string) (int, error) {
	rel := CleanPrefix(relPrefix)
	if rel == "" {
		return 0, errors.New("impossible de supprimer la racine du montage")
	}
	fullPref := c.fullKey(rel)
	deleted := 0
	var contToken string
	for page := 0; page < 50; page++ {
		q := url.Values{
			"list-type": {"2"},
			"prefix":    {fullPref},
			"max-keys":  {"1000"},
		}
		if contToken != "" {
			q.Set("continuation-token", contToken)
		}
		req, err := c.newSignedRequest(ctx, http.MethodGet, "", q, nil, 0, sha256Hex(nil), nil)
		if err != nil {
			return deleted, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return deleted, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if readErr != nil {
			return deleted, readErr
		}
		if resp.StatusCode >= 300 {
			return deleted, parseS3Error(resp.StatusCode, body)
		}
		var parsed listBucketResult
		if err := xml.Unmarshal(body, &parsed); err != nil {
			return deleted, err
		}
		for _, obj := range parsed.Contents {
			if err := c.deleteRawKey(ctx, obj.Key); err != nil {
				return deleted, err
			}
			deleted++
		}
		if !parsed.IsTruncated || parsed.NextContinuationToken == "" {
			break
		}
		contToken = parsed.NextContinuationToken
	}
	return deleted, nil
}

func (c *Client) RenameObject(ctx context.Context, relKey, newName string) (string, error) {
	srcClean, err := CleanKey(relKey)
	if err != nil {
		return "", err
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

	copySrc := "/" + s3EncodeSegment(c.cfg.Bucket) + s3EncodePath("/"+c.fullKey(srcClean))
	req, err := c.newSignedRequest(ctx, http.MethodPut, c.fullKey(dstRel), nil, bytes.NewReader(nil), 0, sha256Hex(nil), map[string]string{
		"X-Amz-Copy-Source": copySrc,
	})
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", parseS3Error(resp.StatusCode, b)
	}
	if err := c.deleteRawKey(ctx, c.fullKey(srcClean)); err != nil {
		return dstRel, err
	}
	return dstRel, nil
}
