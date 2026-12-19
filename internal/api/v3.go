package api

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/thumb"
)

const maxBatchItems = 500

/* ---------- Miniatures d'images (pur Go, cache disque) ---------- */

func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	if s.thumbs == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "miniatures indisponibles"})
		return
	}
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
	if !thumb.SupportedMIME(rec.MimeType) {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "miniature non supportée pour ce format"})
		return
	}

	etag := `"` + rec.SHA256 + `-t"`
	if r.Header.Get("If-None-Match") == etag {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}

	data, err := s.thumbs.GetOrGenerate(r.Context(), rec.StorageKey, func() (io.ReadSeekCloser, int64, error) {
		rc, info, err := s.store.Get(r.Context(), rec.StorageKey)
		if err != nil {
			return nil, 0, err
		}
		return rc, info.Size, nil
	})
	if err != nil {
		if errors.Is(err, thumb.ErrUnsupported) || errors.Is(err, thumb.ErrTooLarge) {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération de la miniature impossible"})
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

/* ---------- Import de dossiers complets : création idempotente de chemin ---------- */

func (s *Server) handleEnsureFolderPath(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		ParentID *string  `json:"parentId"`
		Segments []string `json:"segments"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.Segments) == 0 || len(body.Segments) > 32 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chemin invalide (1 à 32 niveaux)"})
		return
	}
	cleanSegs := make([]string, 0, len(body.Segments))
	for _, raw := range body.Segments {
		seg, err := validateName(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom de dossier invalide dans le chemin : " + err.Error()})
			return
		}
		cleanSegs = append(cleanSegs, seg)
	}
	var parentID *string
	if body.ParentID != nil && strings.TrimSpace(*body.ParentID) != "" {
		pid := strings.TrimSpace(*body.ParentID)
		if _, err := uuid.Parse(pid); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier parent invalide"})
			return
		}
		parentID = &pid
	}

	folder, err := s.repo.EnsureFolderPath(r.Context(), u.ID, parentID, cleanSegs)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier parent introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du chemin impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folder": folder})
}

/* ---------- Actions groupées (sélection multiple) ---------- */

func (s *Server) handleBatchTrash(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		FileIDs   []string `json:"fileIds"`
		FolderIDs []string `json:"folderIds"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.FileIDs)+len(body.FolderIDs) == 0 || len(body.FileIDs)+len(body.FolderIDs) > maxBatchItems {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sélection vide ou trop grande"})
		return
	}

	trashedFiles := 0
	trashedFolders := 0
	for _, id := range body.FolderIDs {
		if _, err := uuid.Parse(id); err != nil {
			continue
		}
		if _, err := s.repo.TrashFolderTree(r.Context(), u.ID, id); err == nil {
			trashedFolders++
		}
	}
	for _, id := range body.FileIDs {
		if _, err := uuid.Parse(id); err != nil {
			continue
		}
		if err := s.repo.TrashFile(r.Context(), u.ID, id); err == nil {
			trashedFiles++
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{
		"trashedFiles":   trashedFiles,
		"trashedFolders": trashedFolders,
	})
}

func (s *Server) handleBatchMove(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		FileIDs        []string       `json:"fileIds"`
		FolderIDs      []string       `json:"folderIds"`
		TargetFolderID nullableString `json:"targetFolderId"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.FileIDs)+len(body.FolderIDs) == 0 || len(body.FileIDs)+len(body.FolderIDs) > maxBatchItems {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sélection vide ou trop grande"})
		return
	}

	var target *string
	if body.TargetFolderID.Value != nil {
		if _, err := uuid.Parse(*body.TargetFolderID.Value); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier cible invalide"})
			return
		}
		if _, err := s.repo.GetFolder(r.Context(), u.ID, *body.TargetFolderID.Value); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier cible introuvable"})
			return
		}
		target = body.TargetFolderID.Value
	}

	movedFiles := 0
	movedFolders := 0
	skipped := 0

	for _, id := range body.FolderIDs {
		if _, err := uuid.Parse(id); err != nil {
			skipped++
			continue
		}
		cur, err := s.repo.GetFolder(r.Context(), u.ID, id)
		if err != nil {
			skipped++
			continue
		}
		if _, err := s.repo.UpdateFolder(r.Context(), u.ID, id, cur.Name, target, cur.Color); err != nil {
			skipped++
			continue
		}
		movedFolders++
	}
	for _, id := range body.FileIDs {
		if _, err := uuid.Parse(id); err != nil {
			skipped++
			continue
		}
		cur, err := s.repo.GetFile(r.Context(), u.ID, id)
		if err != nil {
			skipped++
			continue
		}
		if _, err := s.repo.UpdateFile(r.Context(), u.ID, id, cur.Name, target); err != nil {
			skipped++
			continue
		}
		movedFiles++
	}

	writeJSON(w, http.StatusOK, map[string]int{
		"movedFiles":   movedFiles,
		"movedFolders": movedFolders,
		"skipped":      skipped,
	})
}

func (s *Server) handleBatchArchive(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		FileIDs   []string `json:"fileIds"`
		FolderIDs []string `json:"folderIds"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.FileIDs)+len(body.FolderIDs) == 0 || len(body.FileIDs)+len(body.FolderIDs) > maxBatchItems {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sélection vide ou trop grande"})
		return
	}

	// Pré-collecte toutes les entrées valides avant d'envoyer les en-têtes HTTP 200
	var entries []db.ArchiveEntry
	seen := make(map[string]bool)
	uniquePath := func(raw string, isDir bool) string {
		clean := sanitizeZipPath(raw)
		if clean == "" {
			return ""
		}
		cand := clean
		if isDir {
			if seen[cand+"/"] {
				return ""
			}
			seen[cand+"/"] = true
			return cand + "/"
		}
		for i := 2; seen[cand]; i++ {
			cand = fmt.Sprintf("%s (%d)", clean, i)
		}
		seen[cand] = true
		return cand
	}

	for _, fid := range body.FolderIDs {
		if _, err := uuid.Parse(fid); err != nil {
			continue
		}
		root, subEntries, err := s.repo.FolderArchiveEntries(r.Context(), u.ID, fid)
		if err != nil {
			continue
		}
		if p := uniquePath(root.Name, true); p != "" {
			entries = append(entries, db.ArchiveEntry{RelPath: p, IsDir: true, CreatedAt: root.CreatedAt})
		}
		for _, e := range subEntries {
			full := root.Name + "/" + strings.TrimSuffix(e.RelPath, "/")
			if p := uniquePath(full, e.IsDir); p != "" {
				e.RelPath = p
				entries = append(entries, e)
			}
		}
	}

	for _, id := range body.FileIDs {
		if _, err := uuid.Parse(id); err != nil {
			continue
		}
		rec, err := s.repo.GetFile(r.Context(), u.ID, id)
		if err != nil {
			continue
		}
		if p := uniquePath(rec.Name, false); p != "" {
			entries = append(entries, db.ArchiveEntry{
				RelPath:    p,
				IsDir:      false,
				StorageKey: rec.StorageKey,
				Size:       rec.Size,
				MimeType:   rec.MimeType,
				CreatedAt:  rec.CreatedAt,
			})
		}
	}

	if len(entries) == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "aucun élément valide à archiver"})
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="selection.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	zw := zip.NewWriter(w)
	defer zw.Close()

	for _, entry := range entries {
		if entry.IsDir {
			_, _ = zw.CreateHeader(&zip.FileHeader{
				Name:     entry.RelPath,
				Method:   zip.Store,
				Modified: time.Unix(entry.CreatedAt, 0),
			})
			continue
		}
		rc, info, err := s.store.Get(r.Context(), entry.StorageKey)
		if err != nil {
			continue
		}
		method := zip.Store
		if shouldDeflate(entry.MimeType) {
			method = zip.Deflate
		}
		fw, err := zw.CreateHeader(&zip.FileHeader{
			Name:     entry.RelPath,
			Method:   method,
			Modified: info.ModTime,
		})
		if err != nil {
			_ = rc.Close()
			return
		}
		_, copyErr := io.Copy(fw, rc)
		_ = rc.Close()
		if copyErr != nil {
			return
		}
	}
}
