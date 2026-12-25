package api

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

// nullableString distingue un champ absent, explicitement null (racine), ou défini (UUID).
type nullableString struct {
	Set   bool
	Value *string
}

func (n *nullableString) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		n.Value = nil
		return nil
	}
	n.Value = &s
	return nil
}

/* ---------- Liste globale des dossiers ---------- */

func (s *Server) handleListAllFolders(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	folders, err := s.repo.ListAllFolders(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des dossiers impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": folders})
}

/* ---------- Renommer & déplacer (fichiers et dossiers) ---------- */

func (s *Server) handleUpdateFile(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de fichier invalide"})
		return
	}
	var body struct {
		Name     *string        `json:"name"`
		FolderID nullableString `json:"folderId"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}

	cur, err := s.repo.GetFile(r.Context(), u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	newName := cur.Name
	if body.Name != nil {
		valid, err := validateName(*body.Name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		newName = valid
	}

	newFolder := cur.FolderID
	if body.FolderID.Set {
		if body.FolderID.Value != nil {
			if _, err := uuid.Parse(*body.FolderID.Value); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier cible invalide"})
				return
			}
		}
		newFolder = body.FolderID.Value
	}

	updated, err := s.repo.UpdateFile(r.Context(), u.ID, id, newName, newFolder)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier ou dossier cible introuvable"})
		case errors.Is(err, db.ErrConflict):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "un fichier de ce nom existe déjà dans ce dossier"})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "modification impossible"})
		}
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleUpdateFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
		return
	}
	var body struct {
		Name     *string        `json:"name"`
		ParentID nullableString `json:"parentId"`
		Color    nullableString `json:"color"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}

	cur, err := s.repo.GetFolder(r.Context(), u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	newName := cur.Name
	if body.Name != nil {
		valid, err := validateName(*body.Name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		newName = valid
	}

	newParent := cur.ParentID
	if body.ParentID.Set {
		if body.ParentID.Value != nil {
			if _, err := uuid.Parse(*body.ParentID.Value); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier parent invalide"})
				return
			}
		}
		newParent = body.ParentID.Value
	}

	newColor := cur.Color
	if body.Color.Set {
		c, err := validateFolderColor(body.Color.Value)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		newColor = c
	}

	updated, err := s.repo.UpdateFolder(r.Context(), u.ID, id, newName, newParent, newColor)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrCycle):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": db.ErrCycle.Error()})
		case errors.Is(err, db.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier cible introuvable"})
		case errors.Is(err, db.ErrConflict):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "un dossier de ce nom existe déjà ici"})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "modification impossible"})
		}
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

/* ---------- Prévisualisation sécurisée ---------- */

var safePreviewMIMEs = map[string]string{
	"image/jpeg":      "image/jpeg",
	"image/png":       "image/png",
	"image/gif":       "image/gif",
	"image/webp":      "image/webp",
	"image/avif":      "image/avif",
	"video/mp4":       "video/mp4",
	"video/webm":      "video/webm",
	"video/ogg":       "video/ogg",
	"audio/mpeg":      "audio/mpeg",
	"audio/mp4":       "audio/mp4",
	"audio/ogg":       "audio/ogg",
	"audio/wav":       "audio/wav",
	"audio/x-wav":     "audio/wav",
	"audio/webm":      "audio/webm",
	"audio/flac":      "audio/flac",
	"audio/aac":       "audio/aac",
	"application/pdf": "application/pdf",
}

var textPreviewExts = map[string]bool{
	".txt": true, ".md": true, ".markdown": true, ".csv": true, ".tsv": true,
	".json": true, ".yaml": true, ".yml": true, ".toml": true, ".ini": true, ".conf": true, ".env": true, ".log": true,
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
	".py": true, ".rs": true, ".sh": true, ".bash": true, ".zsh": true, ".sql": true,
	".css": true, ".scss": true, ".c": true, ".h": true, ".cpp": true, ".java": true, ".php": true, ".rb": true,
	".dockerfile": true, ".gitignore": true,
}

// resolvePreviewMIME renvoie le Content-Type sûr pour un affichage inline,
// ou "" si le fichier ne doit jamais être affiché inline (HTML, SVG, exécutables…).
func resolvePreviewMIME(name, storedMIME string) string {
	m := strings.ToLower(strings.TrimSpace(storedMIME))
	if safe, ok := safePreviewMIMEs[m]; ok {
		return safe
	}
	// Jamais de rendu inline HTML, SVG, XML ou JS actif dans l'origine de l'app.
	if m == "text/html" || m == "image/svg+xml" || m == "application/xhtml+xml" {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".html" || ext == ".htm" || ext == ".svg" || ext == ".xhtml" {
		return ""
	}
	if m == "text/plain" || m == "text/markdown" || m == "text/csv" || m == "application/json" || textPreviewExts[ext] {
		return "text/plain; charset=utf-8"
	}
	return ""
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de fichier invalide"})
		return
	}
	rec, err := s.repo.GetFile(r.Context(), u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	previewMIME := resolvePreviewMIME(rec.Name, rec.MimeType)
	if previewMIME == "" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "aperçu non disponible pour ce type de fichier"})
		return
	}

	rc, info, err := s.store.Get(r.Context(), rec.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "contenu introuvable sur le stockage"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture impossible"})
		return
	}
	defer rc.Close()

	cd := mime.FormatMediaType("inline", map[string]string{"filename": rec.Name})
	if cd == "" {
		cd = "inline"
	}
	// Autorise uniquement l'intégration dans un <iframe> de notre propre origine (ex. visionneuse PDF)
	// tout en interdisant strictement tout script dans le contenu servi.
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'")
	w.Header().Set("Content-Type", previewMIME)
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("ETag", `"`+rec.SHA256+`"`)
	w.Header().Set("Cache-Control", "private, no-cache")

	http.ServeContent(w, r, rec.Name, info.ModTime, rc)
}

/* ---------- Téléchargement ZIP d'un dossier en streaming pur ---------- */

func shouldDeflate(mimeType string) bool {
	return strings.HasPrefix(mimeType, "text/") ||
		mimeType == "application/json" ||
		mimeType == "application/xml" ||
		mimeType == "application/javascript"
}

func sanitizeZipPath(p string) string {
	clean := path.Clean("/" + strings.ReplaceAll(p, `\`, "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
		return ""
	}
	return clean
}

func (s *Server) handleFolderArchive(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
		return
	}
	folder, entries, err := s.repo.FolderArchiveEntries(r.Context(), u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "préparation de l'archive impossible"})
		return
	}

	zipName := folder.Name + ".zip"
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": zipName})
	if cd == "" {
		cd = `attachment; filename="archive.zip"`
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	zw := zip.NewWriter(w)
	defer zw.Close()

	for _, entry := range entries {
		safePath := sanitizeZipPath(entry.RelPath)
		if safePath == "" {
			continue
		}
		if entry.IsDir {
			hdr := &zip.FileHeader{
				Name:     safePath + "/",
				Method:   zip.Store,
				Modified: time.Unix(entry.CreatedAt, 0),
			}
			if _, err := zw.CreateHeader(hdr); err != nil {
				s.log.Warn("écriture dossier zip interrompue", "error", err)
				return
			}
			continue
		}

		rc, info, err := s.store.Get(r.Context(), entry.StorageKey)
		if err != nil {
			s.log.Warn("lecture fichier pour zip échouée", "key", entry.StorageKey, "error", err)
			continue
		}
		method := zip.Store
		if shouldDeflate(entry.MimeType) {
			method = zip.Deflate
		}
		hdr := &zip.FileHeader{
			Name:     safePath,
			Method:   method,
			Modified: info.ModTime,
		}
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = rc.Close()
			s.log.Warn("création entrée zip interrompue", "error", err)
			return
		}
		_, copyErr := io.Copy(fw, rc)
		_ = rc.Close()
		if copyErr != nil {
			s.log.Warn("streaming zip interrompu", "error", copyErr)
			return
		}
	}
}

/* ---------- Corbeille ---------- */

func (s *Server) handleListTrash(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	list, err := s.repo.ListTrash(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de la corbeille impossible"})
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleRestoreTrash(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if _, err := uuid.Parse(body.ID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}

	switch body.Kind {
	case "file":
		rec, err := s.repo.RestoreFile(r.Context(), u.ID, body.ID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable dans la corbeille"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "restauration impossible"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"restored": true, "file": rec})
	case "folder":
		f, err := s.repo.RestoreFolderTree(r.Context(), u.ID, body.ID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable dans la corbeille"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "restauration impossible"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"restored": true, "folder": f})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type attendu : file ou folder"})
	}
}

func (s *Server) handlePurgeTrashItem(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	kind := r.PathValue("kind")
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}

	var keys []string
	switch kind {
	case "file":
		k, err := s.repo.PurgeFile(r.Context(), u.ID, id)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable dans la corbeille"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression définitive impossible"})
			return
		}
		keys = []string{k}
	case "folder":
		ks, err := s.repo.PurgeFolderTree(r.Context(), u.ID, id)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable dans la corbeille"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression définitive impossible"})
			return
		}
		keys = ks
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type attendu : file ou folder"})
		return
	}

	for _, k := range keys {
		if err := s.store.Delete(r.Context(), k); err != nil {
			s.log.Warn("suppression blob purge échouée", "key", k, "error", err)
		}
		if s.thumbs != nil {
			s.thumbs.Delete(k)
		}
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "trash.purge", kind+" "+id, true)
	writeJSON(w, http.StatusOK, map[string]any{"purged": true, "blobsRemoved": len(keys)})
}

func (s *Server) handleEmptyTrash(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	keys, err := s.repo.EmptyTrash(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "vidage de la corbeille impossible"})
		return
	}
	for _, k := range keys {
		if err := s.store.Delete(r.Context(), k); err != nil {
			s.log.Warn("suppression blob vidage corbeille échouée", "key", k, "error", err)
		}
		if s.thumbs != nil {
			s.thumbs.Delete(k)
		}
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "trash.empty", "corbeille vidée", true)
	writeJSON(w, http.StatusOK, map[string]any{"emptied": true, "blobsRemoved": len(keys)})
}

/* ---------- Recherche globale & filtrée ---------- */

func matchFileTypeFilter(f db.FileRecord, ftype string) bool {
	m := strings.ToLower(f.MimeType)
	ext := strings.ToLower(filepath.Ext(f.Name))
	switch ftype {
	case "image":
		return strings.HasPrefix(m, "image/")
	case "video":
		return strings.HasPrefix(m, "video/")
	case "audio":
		return strings.HasPrefix(m, "audio/")
	case "pdf":
		return m == "application/pdf" || ext == ".pdf"
	case "archive":
		return m == "application/zip" || ext == ".zip" || ext == ".tar" || ext == ".gz" || ext == ".tgz" || ext == ".7z" || ext == ".rar"
	case "doc":
		return strings.HasPrefix(m, "text/") || m == "application/json" || ext == ".md" || ext == ".txt" || ext == ".csv" || ext == ".docx" || ext == ".xlsx" || ext == ".odt"
	default:
		return true
	}
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	ftype := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("type")))
	tagID := strings.TrimSpace(r.URL.Query().Get("tag"))
	daysStr := strings.TrimSpace(r.URL.Query().Get("days"))
	sizeFilter := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("size"))) // "small" (<1Mo), "medium" (1-50Mo), "large" (>50Mo)
	searchContent := r.URL.Query().Get("content") == "1" || r.URL.Query().Get("content") == "true"

	hasFilter := ftype != "" || tagID != "" || daysStr != "" || sizeFilter != ""
	if len(q) == 0 && !hasFilter {
		writeJSON(w, http.StatusOK, map[string]any{
			"query":       "",
			"folders":     []db.Folder{},
			"files":       []db.FileRecord{},
			"folderPaths": map[string]string{},
			"snippets":    map[string]string{},
		})
		return
	}
	if len(q) > 128 {
		q = q[:128]
	}

	var res db.SearchResult
	var err error
	if len(q) > 0 {
		res, err = s.repo.Search(r.Context(), u.ID, q)
	} else {
		// Recherche filtrée sans texte : parcourt tous les fichiers actifs de l'utilisateur
		allFiles, fErr := s.repo.ListAllActiveFiles(r.Context())
		if fErr != nil {
			err = fErr
		} else {
			res.Folders = []db.Folder{}
			res.Files = []db.FileRecord{}
			for _, f := range allFiles {
				if f.UserID == u.ID {
					res.Files = append(res.Files, f)
				}
			}
		}
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "recherche impossible"})
		return
	}

	snippets := map[string]string{}
	if searchContent && len(q) >= 2 {
		qLower := strings.ToLower(q)
		seenIDs := make(map[string]bool, len(res.Files))
		for _, f := range res.Files {
			seenIDs[f.ID] = true
		}
		if allFiles, fErr := s.repo.ListAllActiveFiles(r.Context()); fErr == nil {
			deadline := time.Now().Add(3 * time.Second)
			scanned := 0
			for _, f := range allFiles {
				if f.UserID != u.ID || f.Size <= 0 || f.Size > 2<<20 {
					continue
				}
				if !isFullTextSearchable(f) {
					continue
				}
				if scanned >= 500 || time.Now().After(deadline) {
					break
				}
				scanned++
				rc, _, gErr := s.store.Get(r.Context(), f.StorageKey)
				if gErr != nil {
					continue
				}
				raw, _ := io.ReadAll(io.LimitReader(rc, 512*1024))
				_ = rc.Close()
				if snippet, ok := extractTextSnippet(string(raw), qLower); ok {
					snippets[f.ID] = snippet
					if !seenIDs[f.ID] {
						seenIDs[f.ID] = true
						res.Files = append(res.Files, f)
					}
				}
			}
		}
	}

	// Si un filtre de fichier est actif, masque les dossiers et filtre les fichiers
	if hasFilter {
		res.Folders = []db.Folder{}
		var tagSet map[string]bool
		if tagID != "" {
			tagSet = make(map[string]bool)
			if links, lErr := s.repo.ListUserFileTagLinks(r.Context(), u.ID); lErr == nil {
				for fid, tids := range links {
					for _, tid := range tids {
						if tid == tagID {
							tagSet[fid] = true
							break
						}
					}
				}
			}
		}
		var minCreated int64
		if daysStr != "" {
			if d, pErr := strconv.Atoi(daysStr); pErr == nil && d > 0 {
				minCreated = time.Now().Add(-time.Duration(d) * 24 * time.Hour).Unix()
			}
		}

		filtered := make([]db.FileRecord, 0, len(res.Files))
		for _, f := range res.Files {
			if ftype != "" && !matchFileTypeFilter(f, ftype) {
				continue
			}
			if tagSet != nil && !tagSet[f.ID] {
				continue
			}
			if minCreated > 0 && f.CreatedAt < minCreated {
				continue
			}
			if sizeFilter == "small" && f.Size >= 1<<20 {
				continue
			}
			if sizeFilter == "medium" && (f.Size < 1<<20 || f.Size > 50<<20) {
				continue
			}
			if sizeFilter == "large" && f.Size <= 50<<20 {
				continue
			}
			filtered = append(filtered, f)
		}
		res.Files = filtered
	}

	// Construit un index des chemins lisibles ("Documents / Factures") pour situer chaque résultat
	allFolders, _ := s.repo.ListAllFolders(r.Context(), u.ID)
	byID := make(map[string]db.Folder, len(allFolders))
	for _, f := range allFolders {
		byID[f.ID] = f
	}
	paths := make(map[string]string, len(allFolders))
	for _, f := range allFolders {
		parts := []string{}
		cur := f
		for depth := 0; depth < 64; depth++ {
			parts = append([]string{cur.Name}, parts...)
			if cur.ParentID == nil {
				break
			}
			parent, ok := byID[*cur.ParentID]
			if !ok {
				break
			}
			cur = parent
		}
		paths[f.ID] = strings.Join(parts, " / ")
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"query":       q,
		"folders":     res.Folders,
		"files":       res.Files,
		"folderPaths": paths,
		"snippets":    snippets,
	})
}

func isFullTextSearchable(f db.FileRecord) bool {
	if strings.HasPrefix(f.MimeType, "text/") || f.MimeType == "application/json" || f.MimeType == "application/xml" || f.MimeType == "application/javascript" {
		return true
	}
	ext := strings.ToLower(filepath.Ext(f.Name))
	switch ext {
	case ".txt", ".md", ".markdown", ".json", ".yaml", ".yml", ".toml", ".ini", ".conf", ".env", ".log",
		".csv", ".tsv", ".xml", ".html", ".htm", ".css", ".js", ".jsx", ".ts", ".tsx", ".go", ".py",
		".rs", ".sh", ".bash", ".zsh", ".sql", ".c", ".h", ".cpp", ".java", ".php", ".rb", ".dockerfile":
		return true
	}
	return false
}

func extractTextSnippet(text, qLower string) (string, bool) {
	lower := strings.ToLower(text)
	idx := strings.Index(lower, qLower)
	if idx < 0 {
		return "", false
	}
	start := idx - 45
	if start < 0 {
		start = 0
	}
	end := idx + len(qLower) + 75
	if end > len(text) {
		end = len(text)
	}
	// Aligne sur des frontières UTF-8 valides
	for start > 0 && (text[start]&0xC0) == 0x80 {
		start--
	}
	for end < len(text) && (text[end]&0xC0) == 0x80 {
		end++
	}
	frag := strings.Join(strings.Fields(text[start:end]), " ")
	if start > 0 {
		frag = "…" + frag
	}
	if end < len(text) {
		frag = frag + "…"
	}
	return frag, true
}
