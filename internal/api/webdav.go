package api

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
	"cloud/internal/storage"
)

/* ---------- Verrous WebDAV Classe 2 (en mémoire, bornés et auto-nettoyés) ---------- */

type davLock struct {
	token   string
	userID  string
	path    string
	expires time.Time
}

type davLockManager struct {
	mu    sync.Mutex
	locks map[string]davLock
}

func newDAVLockManager() *davLockManager {
	return &davLockManager{locks: make(map[string]davLock)}
}

func (m *davLockManager) acquire(userID, davPath string, ttl time.Duration) string {
	if ttl <= 0 || ttl > time.Hour {
		ttl = 30 * time.Minute
	}
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, l := range m.locks {
		if now.After(l.expires) {
			delete(m.locks, k)
		}
	}
	// Plafond anti-épuisement mémoire
	if len(m.locks) >= 1024 {
		for k := range m.locks {
			delete(m.locks, k)
			if len(m.locks) < 1000 {
				break
			}
		}
	}
	tok := "opaquelocktoken:" + uuid.NewString()
	m.locks[tok] = davLock{
		token:   tok,
		userID:  userID,
		path:    davPath,
		expires: now.Add(ttl),
	}
	return tok
}

func (m *davLockManager) release(userID, rawToken string) {
	tok := strings.TrimSpace(rawToken)
	tok = strings.TrimPrefix(tok, "<")
	tok = strings.TrimSuffix(tok, ">")
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, ok := m.locks[tok]; ok && l.userID == userID {
		delete(m.locks, tok)
	}
}

/* ---------- Entrée WebDAV (/dav et /dav/) ---------- */

func (s *Server) handleWebDAV(w http.ResponseWriter, r *http.Request) {
	// Service opt-in strict : tant que l'admin ne l'a pas activé dans Paramètres,
	// aucune exposition WebDAV n'existe.
	if !s.isWebDAVEnabled(r.Context()) {
		http.NotFound(w, r)
		return
	}

	// Authentification HTTP Basic strictement via mot de passe d'application (jamais via cookie ni mot de passe principal)
	user, ok := s.authenticateWebDAV(w, r)
	if !ok {
		return
	}

	// En-têtes WebDAV standard
	w.Header().Set("DAV", "1, 2")
	w.Header().Set("MS-Author-Via", "DAV")
	w.Header().Set("Cache-Control", "no-store")

	if r.Method == http.MethodOptions {
		w.Header().Set("Allow", "OPTIONS, GET, HEAD, PUT, DELETE, MKCOL, MOVE, COPY, PROPFIND, PROPPATCH, LOCK, UNLOCK")
		w.WriteHeader(http.StatusOK)
		return
	}

	segs, err := parseDAVSegments(r.URL.Path)
	if err != nil {
		http.Error(w, "chemin invalide", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case "PROPFIND":
		s.davPropfind(w, r, user, segs)
	case "PROPPATCH":
		s.davProppatch(w, r, segs)
	case http.MethodGet, http.MethodHead:
		s.davGet(w, r, user, segs)
	case http.MethodPut:
		s.davPut(w, r, user, segs)
	case "MKCOL":
		s.davMkcol(w, r, user, segs)
	case http.MethodDelete:
		s.davDelete(w, r, user, segs)
	case "MOVE":
		s.davMove(w, r, user, segs)
	case "COPY":
		s.davCopy(w, r, user, segs)
	case "LOCK":
		s.davLock(w, r, user, segs)
	case "UNLOCK":
		s.davUnlock(w, r, user)
	default:
		w.Header().Set("Allow", "OPTIONS, GET, HEAD, PUT, DELETE, MKCOL, MOVE, COPY, PROPFIND, PROPPATCH, LOCK, UNLOCK")
		http.Error(w, "méthode non supportée", http.StatusMethodNotAllowed)
	}
}

func (s *Server) authenticateWebDAV(w http.ResponseWriter, r *http.Request) (db.User, bool) {
	username, secret, ok := r.BasicAuth()
	if !ok || strings.TrimSpace(username) == "" || secret == "" {
		w.Header().Set("WWW-Authenticate", `Basic realm="Cloud WebDAV", charset="UTF-8"`)
		http.Error(w, "authentification WebDAV requise (mot de passe d'application)", http.StatusUnauthorized)
		return db.User{}, false
	}

	uname := strings.TrimSpace(username)
	ipKey := "dav:" + s.clientIP(r)
	userKey := "dav-u:" + strings.ToLower(uname)
	if !s.limiter.Reserve(ipKey) {
		http.Error(w, "trop de tentatives", http.StatusTooManyRequests)
		return db.User{}, false
	}
	if !s.limiter.Reserve(userKey) {
		s.limiter.Release(ipKey)
		http.Error(w, "trop de tentatives", http.StatusTooManyRequests)
		return db.User{}, false
	}

	u, err := s.repo.GetUserByUsername(r.Context(), uname)
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Basic realm="Cloud WebDAV", charset="UTF-8"`)
		http.Error(w, "identifiants invalides", http.StatusUnauthorized)
		return db.User{}, false
	}

	appPasses, err := s.repo.ListUserAppPasswords(r.Context(), u.ID)
	if err != nil {
		s.limiter.Release(ipKey)
		s.limiter.Release(userKey)
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return db.User{}, false
	}

	var matched *db.AppPassword
	for i := range appPasses {
		if auth.VerifyAppPassword(secret, appPasses[i].SecretHash) {
			matched = &appPasses[i]
			break
		}
	}
	if matched == nil {
		s.audit(r, &u.ID, u.Username, "webdav.auth", "échec mot de passe d'application", false)
		w.Header().Set("WWW-Authenticate", `Basic realm="Cloud WebDAV", charset="UTF-8"`)
		http.Error(w, "mot de passe d'application invalide", http.StatusUnauthorized)
		return db.User{}, false
	}

	s.limiter.Clear(ipKey)
	s.limiter.Clear(userKey)

	now := time.Now().Unix()
	if matched.LastUsedAt == nil || now-*matched.LastUsedAt >= 60 {
		_ = s.repo.TouchAppPassword(r.Context(), matched.ID, now)
	}
	return u, true
}

/* ---------- Résolution des chemins WebDAV ---------- */

func parseDAVSegments(rawPath string) ([]string, error) {
	if rawPath != "/dav" && !strings.HasPrefix(rawPath, "/dav/") {
		return nil, errors.New("préfixe /dav requis")
	}
	rel := strings.TrimPrefix(rawPath, "/dav")
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return nil, nil
	}
	rawParts := strings.Split(rel, "/")
	segs := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		if p == "" || p == "." || p == ".." {
			return nil, errors.New("segment invalide")
		}
		if _, err := validateName(p); err != nil {
			return nil, err
		}
		segs = append(segs, p)
	}
	return segs, nil
}

func davHref(segs []string, isDir bool) string {
	if len(segs) == 0 {
		return "/dav/"
	}
	var b strings.Builder
	b.WriteString("/dav")
	for _, seg := range segs {
		b.WriteByte('/')
		b.WriteString(url.PathEscape(seg))
	}
	if isDir {
		b.WriteByte('/')
	}
	return b.String()
}

type davNode struct {
	isRoot bool
	isDir  bool
	folder *db.Folder
	file   *db.FileRecord
}

func (s *Server) resolveDAVNode(ctx context.Context, userID string, segs []string) (davNode, error) {
	if len(segs) == 0 {
		return davNode{isRoot: true, isDir: true}, nil
	}
	var parentID *string
	for i := 0; i < len(segs)-1; i++ {
		f, err := s.repo.FindFolderByName(ctx, userID, parentID, segs[i])
		if err != nil {
			return davNode{}, err
		}
		id := f.ID
		parentID = &id
	}
	leaf := segs[len(segs)-1]
	if f, err := s.repo.FindFolderByName(ctx, userID, parentID, leaf); err == nil {
		return davNode{isDir: true, folder: &f}, nil
	} else if !errors.Is(err, db.ErrNotFound) {
		return davNode{}, err
	}
	if file, err := s.repo.FindFileByName(ctx, userID, parentID, leaf); err == nil {
		return davNode{isDir: false, file: &file}, nil
	} else if !errors.Is(err, db.ErrNotFound) {
		return davNode{}, err
	}
	return davNode{}, db.ErrNotFound
}

func (s *Server) resolveDAVParent(ctx context.Context, userID string, segs []string) (*string, string, error) {
	if len(segs) == 0 {
		return nil, "", errors.New("racine invalide")
	}
	var parentID *string
	for i := 0; i < len(segs)-1; i++ {
		f, err := s.repo.FindFolderByName(ctx, userID, parentID, segs[i])
		if err != nil {
			return nil, "", err
		}
		id := f.ID
		parentID = &id
	}
	return parentID, segs[len(segs)-1], nil
}

/* ---------- PROPFIND & PROPPATCH ---------- */

type davMultistatus struct {
	XMLName   xml.Name      `xml:"D:multistatus"`
	XmlnsD    string        `xml:"xmlns:D,attr"`
	Responses []davResponse `xml:"D:response"`
}

type davResponse struct {
	Href     string      `xml:"D:href"`
	Propstat davPropstat `xml:"D:propstat"`
}

type davPropstat struct {
	Prop   davProp `xml:"D:prop"`
	Status string  `xml:"D:status"`
}

type davProp struct {
	DisplayName   string           `xml:"D:displayname,omitempty"`
	ResourceType  *davResourceType `xml:"D:resourcetype"`
	ContentLength *int64           `xml:"D:getcontentlength,omitempty"`
	ContentType   string           `xml:"D:getcontenttype,omitempty"`
	LastModified  string           `xml:"D:getlastmodified,omitempty"`
	ETag          string           `xml:"D:getetag,omitempty"`
}

type davResourceType struct {
	Collection *struct{} `xml:"D:collection,omitempty"`
}

func folderDAVResponse(segs []string, f *db.Folder) davResponse {
	name := "Cloud"
	mod := time.Now().UTC()
	etag := `"dir-root"`
	if f != nil {
		name = f.Name
		mod = time.Unix(f.CreatedAt, 0).UTC()
		etag = fmt.Sprintf(`"dir-%s"`, f.ID)
	}
	return davResponse{
		Href: davHref(segs, true),
		Propstat: davPropstat{
			Prop: davProp{
				DisplayName:  name,
				ResourceType: &davResourceType{Collection: &struct{}{}},
				LastModified: mod.Format(http.TimeFormat),
				ETag:         etag,
			},
			Status: "HTTP/1.1 200 OK",
		},
	}
}

func fileDAVResponse(segs []string, f db.FileRecord) davResponse {
	sz := f.Size
	ct := f.MimeType
	if ct == "" {
		ct = "application/octet-stream"
	}
	etag := f.SHA256
	if etag == "" {
		etag = f.ID
	}
	return davResponse{
		Href: davHref(segs, false),
		Propstat: davPropstat{
			Prop: davProp{
				DisplayName:   f.Name,
				ResourceType:  &davResourceType{},
				ContentLength: &sz,
				ContentType:   ct,
				LastModified:  time.Unix(f.CreatedAt, 0).UTC().Format(http.TimeFormat),
				ETag:          fmt.Sprintf(`"%s"`, etag),
			},
			Status: "HTTP/1.1 200 OK",
		},
	}
}

func (s *Server) davPropfind(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	depth := strings.ToLower(strings.TrimSpace(r.Header.Get("Depth")))
	if depth == "infinity" {
		http.Error(w, "Depth: infinity non autorisé", http.StatusForbidden)
		return
	}
	if depth == "" {
		depth = "1"
	}
	if depth != "0" && depth != "1" {
		http.Error(w, "en-tête Depth invalide", http.StatusBadRequest)
		return
	}

	node, err := s.resolveDAVNode(r.Context(), u.ID, segs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}

	responses := []davResponse{}
	if node.isDir {
		responses = append(responses, folderDAVResponse(segs, node.folder))
		if depth == "1" {
			var parentID *string
			if node.folder != nil {
				id := node.folder.ID
				parentID = &id
			}
			subFolders, err := s.repo.ListFolders(r.Context(), u.ID, parentID)
			if err != nil {
				http.Error(w, "erreur interne", http.StatusInternalServerError)
				return
			}
			subFiles, err := s.repo.ListFiles(r.Context(), u.ID, parentID)
			if err != nil {
				http.Error(w, "erreur interne", http.StatusInternalServerError)
				return
			}
			for i := range subFolders {
				childSegs := append(append([]string{}, segs...), subFolders[i].Name)
				responses = append(responses, folderDAVResponse(childSegs, &subFolders[i]))
			}
			for _, f := range subFiles {
				childSegs := append(append([]string{}, segs...), f.Name)
				responses = append(responses, fileDAVResponse(childSegs, f))
			}
		}
	} else {
		responses = append(responses, fileDAVResponse(segs, *node.file))
	}

	ms := davMultistatus{
		XmlnsD:    "DAV:",
		Responses: responses,
	}
	out, err := xml.Marshal(ms)
	if err != nil {
		http.Error(w, "erreur sérialisation XML", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(out)
}

func (s *Server) davProppatch(w http.ResponseWriter, r *http.Request, segs []string) {
	// Certains clients (Finder, Windows) modifient des métadonnées mortes après PUT.
	// On accuse réception proprement en 207 Multi-Status.
	href := davHref(segs, strings.HasSuffix(r.URL.Path, "/"))
	body := fmt.Sprintf(`%s<D:multistatus xmlns:D="DAV:"><D:response><D:href>%s</D:href><D:propstat><D:prop/><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`,
		xml.Header, xmlEscapeText(href))
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(w, body)
}

func xmlEscapeText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

/* ---------- GET / HEAD ---------- */

func (s *Server) davGet(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	node, err := s.resolveDAVNode(r.Context(), u.ID, segs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}
	if node.isDir {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "Collection WebDAV\n")
		return
	}

	f := *node.file
	rc, _, err := s.store.Get(r.Context(), f.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "lecture impossible", http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	ct := f.MimeType
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	if f.SHA256 != "" {
		w.Header().Set("ETag", fmt.Sprintf(`"%s"`, f.SHA256))
	}
	http.ServeContent(w, r, f.Name, time.Unix(f.CreatedAt, 0), rc)
}

/* ---------- PUT ---------- */

func (s *Server) davPut(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	if len(segs) == 0 {
		http.Error(w, "impossible d'écrire sur la racine", http.StatusMethodNotAllowed)
		return
	}
	parentID, leafName, err := s.resolveDAVParent(r.Context(), u.ID, segs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.Error(w, "dossier parent inexistant", http.StatusConflict)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}
	name, err := validateName(leafName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Un dossier du même nom ne peut pas être écrasé par PUT
	if _, err := s.repo.FindFolderByName(r.Context(), u.ID, parentID, name); err == nil {
		http.Error(w, "un dossier porte déjà ce nom", http.StatusMethodNotAllowed)
		return
	}

	var existing *db.FileRecord
	if f, err := s.repo.FindFileByName(r.Context(), u.ID, parentID, name); err == nil {
		existing = &f
	}

	// Vérification préliminaire du quota si Content-Length connu
	if u.QuotaBytes != nil && r.ContentLength > 0 {
		used, err := s.repo.UserUsedBytes(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "erreur interne", http.StatusInternalServerError)
			return
		}
		oldSize := int64(0)
		if existing != nil {
			oldSize = existing.Size
		}
		if used-oldSize+r.ContentLength > *u.QuotaBytes {
			http.Error(w, "quota dépassé", http.StatusInsufficientStorage)
			return
		}
	}

	maxUp := s.maxUploadBytes(r.Context())
	limited := http.MaxBytesReader(w, r.Body, maxUp)
	sniffBuf := make([]byte, 512)
	nSniff, readErr := io.ReadFull(limited, sniffBuf)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		var maxErr *http.MaxBytesError
		if errors.As(readErr, &maxErr) {
			http.Error(w, "fichier trop volumineux", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "lecture du flux impossible", http.StatusBadRequest)
		return
	}
	sniff := sniffBuf[:nSniff]

	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if mimeType == "" {
		if nSniff > 0 {
			mimeType = http.DetectContentType(sniff)
		} else {
			mimeType = "application/octet-stream"
		}
	}
	if semi := strings.IndexByte(mimeType, ';'); semi >= 0 {
		mimeType = strings.TrimSpace(mimeType[:semi])
	}

	newKey := uuid.NewString()
	combined := io.MultiReader(bytes.NewReader(sniff), limited)
	putRes, err := s.store.Put(r.Context(), newKey, combined, maxUp)
	if err != nil {
		_ = s.store.Delete(r.Context(), newKey)
		var maxErr *http.MaxBytesError
		if errors.Is(err, storage.ErrTooLarge) || errors.As(err, &maxErr) {
			http.Error(w, "fichier trop volumineux", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "écriture impossible", http.StatusInternalServerError)
		return
	}
	written := putRes.Size
	shaHex := putRes.SHA256

	// Contrôle définitif du quota après écriture (cas Transfer-Encoding: chunked)
	if u.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(r.Context(), u.ID)
		if err != nil {
			_ = s.store.Delete(r.Context(), newKey)
			http.Error(w, "erreur interne", http.StatusInternalServerError)
			return
		}
		oldSize := int64(0)
		if existing != nil {
			oldSize = existing.Size
		}
		if used-oldSize+written > *u.QuotaBytes {
			_ = s.store.Delete(r.Context(), newKey)
			http.Error(w, "quota dépassé", http.StatusInsufficientStorage)
			return
		}
	}

	if sig, blocked := s.scanUploadedBlob(r.Context(), r, u, name, newKey); blocked {
		_ = s.store.Delete(r.Context(), newKey)
		http.Error(w, "fichier bloqué par l'antivirus : "+sig, http.StatusUnprocessableEntity)
		return
	}

	if existing != nil {
		oldKey, _, err := s.repo.UpdateFileContent(r.Context(), u.ID, existing.ID, newKey, written, shaHex)
		if err != nil {
			_ = s.store.Delete(r.Context(), newKey)
			http.Error(w, "mise à jour impossible", http.StatusInternalServerError)
			return
		}
		if oldKey != "" && oldKey != newKey {
			_ = s.store.Delete(r.Context(), oldKey)
			if s.thumbs != nil {
				s.thumbs.Delete(oldKey)
			}
		}
		s.notifySyncChange(u.ID, parentID)
		w.Header().Set("ETag", fmt.Sprintf(`"%s"`, shaHex))
		w.WriteHeader(http.StatusNoContent)
		return
	}

	rec := db.FileRecord{
		ID:         uuid.NewString(),
		UserID:     u.ID,
		FolderID:   parentID,
		StorageKey: newKey,
		Name:       name,
		Size:       written,
		MimeType:   mimeType,
		SHA256:     shaHex,
		CreatedAt:  time.Now().Unix(),
	}
	if err := s.repo.CreateFile(r.Context(), rec); err != nil {
		_ = s.store.Delete(r.Context(), newKey)
		if errors.Is(err, db.ErrConflict) {
			http.Error(w, "conflit de nom", http.StatusConflict)
			return
		}
		http.Error(w, "enregistrement impossible", http.StatusInternalServerError)
		return
	}
	s.notifySyncChange(u.ID, parentID)
	w.Header().Set("ETag", fmt.Sprintf(`"%s"`, shaHex))
	w.WriteHeader(http.StatusCreated)
}

/* ---------- MKCOL ---------- */

func (s *Server) davMkcol(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	if len(segs) == 0 {
		http.Error(w, "la racine existe déjà", http.StatusMethodNotAllowed)
		return
	}
	parentID, leafName, err := s.resolveDAVParent(r.Context(), u.ID, segs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.Error(w, "dossier parent inexistant", http.StatusConflict)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}
	name, err := validateName(leafName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := s.repo.FindFileByName(r.Context(), u.ID, parentID, name); err == nil {
		http.Error(w, "un fichier existe déjà à cet emplacement", http.StatusMethodNotAllowed)
		return
	}
	f := db.Folder{
		ID:        uuid.NewString(),
		UserID:    u.ID,
		ParentID:  parentID,
		Name:      name,
		CreatedAt: time.Now().Unix(),
	}
	if err := s.repo.CreateFolder(r.Context(), f); err != nil {
		if errors.Is(err, db.ErrConflict) {
			http.Error(w, "le dossier existe déjà", http.StatusMethodNotAllowed)
			return
		}
		http.Error(w, "création impossible", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

/* ---------- DELETE (vers la Corbeille pour sécurité) ---------- */

func (s *Server) davDelete(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	if len(segs) == 0 {
		http.Error(w, "impossible de supprimer la racine", http.StatusForbidden)
		return
	}
	node, err := s.resolveDAVNode(r.Context(), u.ID, segs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}
	if node.isDir {
		if _, err := s.repo.TrashFolderTree(r.Context(), u.ID, node.folder.ID); err != nil {
			http.Error(w, "suppression impossible", http.StatusInternalServerError)
			return
		}
	} else {
		if err := s.repo.TrashFile(r.Context(), u.ID, node.file.ID); err != nil {
			http.Error(w, "suppression impossible", http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

/* ---------- MOVE & COPY ---------- */

func parseDAVDestination(r *http.Request) ([]string, error) {
	dest := strings.TrimSpace(r.Header.Get("Destination"))
	if dest == "" {
		return nil, errors.New("en-tête Destination requis")
	}
	u, err := url.Parse(dest)
	if err != nil {
		return nil, errors.New("Destination invalide")
	}
	if u.Host != "" && !strings.EqualFold(u.Host, r.Host) {
		return nil, errors.New("destination hors hôte refusée")
	}
	return parseDAVSegments(u.Path)
}

func (s *Server) davMove(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	if len(segs) == 0 {
		http.Error(w, "impossible de déplacer la racine", http.StatusForbidden)
		return
	}
	destSegs, err := parseDAVDestination(r)
	if err != nil || len(destSegs) == 0 {
		http.Error(w, "destination invalide", http.StatusBadRequest)
		return
	}
	if strings.Join(segs, "/") == strings.Join(destSegs, "/") {
		http.Error(w, "source et destination identiques", http.StatusForbidden)
		return
	}

	srcNode, err := s.resolveDAVNode(r.Context(), u.ID, segs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}

	destParentID, destLeaf, err := s.resolveDAVParent(r.Context(), u.ID, destSegs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.Error(w, "dossier parent destination inexistant", http.StatusConflict)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}
	destName, err := validateName(destLeaf)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	overwrite := !strings.EqualFold(strings.TrimSpace(r.Header.Get("Overwrite")), "F")
	overwritten := false
	if destNode, err := s.resolveDAVNode(r.Context(), u.ID, destSegs); err == nil {
		if !overwrite {
			http.Error(w, "la destination existe déjà", http.StatusPreconditionFailed)
			return
		}
		if destNode.isDir {
			_, _ = s.repo.TrashFolderTree(r.Context(), u.ID, destNode.folder.ID)
		} else {
			_ = s.repo.TrashFile(r.Context(), u.ID, destNode.file.ID)
		}
		overwritten = true
	}

	if srcNode.isDir {
		if _, err := s.repo.UpdateFolder(r.Context(), u.ID, srcNode.folder.ID, destName, destParentID, srcNode.folder.Color); err != nil {
			if errors.Is(err, db.ErrCycle) || errors.Is(err, db.ErrConflict) {
				http.Error(w, "conflit ou cycle de dossiers", http.StatusConflict)
				return
			}
			http.Error(w, "déplacement impossible", http.StatusInternalServerError)
			return
		}
	} else {
		if _, err := s.repo.UpdateFile(r.Context(), u.ID, srcNode.file.ID, destName, destParentID); err != nil {
			if errors.Is(err, db.ErrConflict) {
				http.Error(w, "conflit de nom", http.StatusConflict)
				return
			}
			http.Error(w, "déplacement impossible", http.StatusInternalServerError)
			return
		}
	}

	if overwritten {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
}

func isSameOrSubpath(parent, target []string) bool {
	if len(target) < len(parent) {
		return false
	}
	for i := range parent {
		if parent[i] != target[i] {
			return false
		}
	}
	return true
}

func (s *Server) davCopy(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	if len(segs) == 0 {
		http.Error(w, "impossible de copier la racine", http.StatusForbidden)
		return
	}
	destSegs, err := parseDAVDestination(r)
	if err != nil || len(destSegs) == 0 {
		http.Error(w, "destination invalide", http.StatusBadRequest)
		return
	}
	if strings.Join(segs, "/") == strings.Join(destSegs, "/") {
		http.Error(w, "source et destination identiques", http.StatusForbidden)
		return
	}
	srcNode, err := s.resolveDAVNode(r.Context(), u.ID, segs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}
	if srcNode.isDir && isSameOrSubpath(segs, destSegs) {
		http.Error(w, "impossible de copier un dossier dans lui-même ou un sous-dossier", http.StatusForbidden)
		return
	}
	destParentID, destLeaf, err := s.resolveDAVParent(r.Context(), u.ID, destSegs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			http.Error(w, "dossier parent destination inexistant", http.StatusConflict)
			return
		}
		http.Error(w, "erreur interne", http.StatusInternalServerError)
		return
	}
	destName, err := validateName(destLeaf)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	overwrite := !strings.EqualFold(strings.TrimSpace(r.Header.Get("Overwrite")), "F")
	overwritten := false
	if destNode, err := s.resolveDAVNode(r.Context(), u.ID, destSegs); err == nil {
		if !overwrite {
			http.Error(w, "la destination existe déjà", http.StatusPreconditionFailed)
			return
		}
		if destNode.isDir {
			_, _ = s.repo.TrashFolderTree(r.Context(), u.ID, destNode.folder.ID)
		} else {
			_ = s.repo.TrashFile(r.Context(), u.ID, destNode.file.ID)
		}
		overwritten = true
	}

	if srcNode.isDir {
		if err := s.copyFolderRecursive(r.Context(), u, srcNode.folder.ID, destParentID, destName, 0); err != nil {
			if strings.Contains(err.Error(), "quota") {
				http.Error(w, "quota dépassé", http.StatusInsufficientStorage)
				return
			}
			http.Error(w, "copie impossible", http.StatusInternalServerError)
			return
		}
	} else {
		if err := s.copySingleFile(r.Context(), u, *srcNode.file, destParentID, destName); err != nil {
			if strings.Contains(err.Error(), "quota") {
				http.Error(w, "quota dépassé", http.StatusInsufficientStorage)
				return
			}
			http.Error(w, "copie impossible", http.StatusInternalServerError)
			return
		}
	}

	if overwritten {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
}

func (s *Server) copySingleFile(ctx context.Context, u db.User, src db.FileRecord, destFolderID *string, destName string) error {
	if u.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, u.ID)
		if err != nil {
			return err
		}
		if used+src.Size > *u.QuotaBytes {
			return errors.New("quota dépassé")
		}
	}
	rc, _, err := s.store.Get(ctx, src.StorageKey)
	if err != nil {
		return err
	}
	defer rc.Close()

	newKey := uuid.NewString()
	putRes, err := s.store.Put(ctx, newKey, rc, s.maxUploadBytes(ctx))
	if err != nil {
		_ = s.store.Delete(ctx, newKey)
		return err
	}
	rec := db.FileRecord{
		ID:         uuid.NewString(),
		UserID:     u.ID,
		FolderID:   destFolderID,
		StorageKey: newKey,
		Name:       destName,
		Size:       putRes.Size,
		MimeType:   src.MimeType,
		SHA256:     putRes.SHA256,
		CreatedAt:  time.Now().Unix(),
	}
	if err := s.repo.CreateFile(ctx, rec); err != nil {
		_ = s.store.Delete(ctx, newKey)
		return err
	}
	return nil
}

func (s *Server) copyFolderRecursive(ctx context.Context, u db.User, srcFolderID string, destParentID *string, destName string, depth int) error {
	if depth > 32 {
		return errors.New("profondeur maximale atteinte")
	}
	newFolder := db.Folder{
		ID:        uuid.NewString(),
		UserID:    u.ID,
		ParentID:  destParentID,
		Name:      destName,
		CreatedAt: time.Now().Unix(),
	}
	if err := s.repo.CreateFolder(ctx, newFolder); err != nil {
		return err
	}
	srcID := srcFolderID
	files, err := s.repo.ListFiles(ctx, u.ID, &srcID)
	if err != nil {
		return err
	}
	newID := newFolder.ID
	for _, f := range files {
		if err := s.copySingleFile(ctx, u, f, &newID, f.Name); err != nil {
			return err
		}
	}
	subFolders, err := s.repo.ListFolders(ctx, u.ID, &srcID)
	if err != nil {
		return err
	}
	for _, sf := range subFolders {
		if err := s.copyFolderRecursive(ctx, u, sf.ID, &newID, sf.Name, depth+1); err != nil {
			return err
		}
	}
	return nil
}

/* ---------- LOCK / UNLOCK ---------- */

func (s *Server) davLock(w http.ResponseWriter, r *http.Request, u db.User, segs []string) {
	tok := s.davLocks.acquire(u.ID, davHref(segs, false), 30*time.Minute)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Lock-Token", "<"+tok+">")
	w.WriteHeader(http.StatusOK)
	body := fmt.Sprintf(`%s<D:prop xmlns:D="DAV:"><D:lockdiscovery><D:activelock><D:locktype><D:write/></D:locktype><D:lockscope><D:exclusive/></D:lockscope><D:depth>0</D:depth><D:timeout>Second-1800</D:timeout><D:locktoken><D:href>%s</D:href></D:locktoken></D:activelock></D:lockdiscovery></D:prop>`,
		xml.Header, xmlEscapeText(tok))
	_, _ = io.WriteString(w, body)
}

func (s *Server) davUnlock(w http.ResponseWriter, r *http.Request, u db.User) {
	s.davLocks.release(u.ID, r.Header.Get("Lock-Token"))
	w.WriteHeader(http.StatusNoContent)
}
