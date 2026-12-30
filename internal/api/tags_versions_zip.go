package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

const (
	maxVersionsPerFile     = 10
	maxZipExtractFiles     = 500
	maxZipExtractTotalSize = 2 << 30 // 2 Go max décompressé (anti zip-bomb)
)

/* ---------- Helper archivage d'une version ---------- */

func (s *Server) archiveFileVersion(ctx context.Context, userID string, old db.FileRecord, oldKey string) {
	if oldKey == "" {
		return
	}
	v := db.FileVersion{
		ID:         uuid.NewString(),
		FileID:     old.ID,
		UserID:     userID,
		StorageKey: oldKey,
		Size:       old.Size,
		MimeType:   old.MimeType,
		SHA256:     old.SHA256,
		CreatedAt:  time.Now().Unix(),
	}
	if err := s.repo.CreateFileVersion(ctx, v); err != nil {
		// Si l'archivage échoue, on évite de fuiter le blob
		_ = s.store.Delete(ctx, oldKey)
		return
	}
	if prunedKeys, err := s.repo.PruneFileVersions(ctx, old.ID, maxVersionsPerFile); err == nil {
		for _, k := range prunedKeys {
			_ = s.store.Delete(ctx, k)
			if s.thumbs != nil {
				s.thumbs.Delete(k)
			}
		}
	}
}

/* ---------- Décompression ZIP sécurisée en ligne ---------- */

// POST /api/v1/files/{id}/extract
func (s *Server) handleExtractZip(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de fichier invalide"})
		return
	}

	zipFile, err := s.repo.GetFile(ctx, u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	if !strings.HasSuffix(strings.ToLower(zipFile.Name), ".zip") && zipFile.MimeType != "application/zip" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "seules les archives .zip peuvent être décompressées"})
		return
	}

	rc, info, err := s.store.Get(ctx, zipFile.StorageKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de l'archive impossible"})
		return
	}
	defer rc.Close()

	ra, ok := rc.(io.ReaderAt)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "stockage incompatible avec la lecture aléatoire ZIP"})
		return
	}

	zr, err := zip.NewReader(ra, info.Size)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "archive ZIP invalide ou corrompue"})
		return
	}
	if len(zr.File) > maxZipExtractFiles {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("archive trop volumineuse (%d entrées max)", maxZipExtractFiles)})
		return
	}

	// Crée un sous-dossier cible portant le nom de l'archive (sans .zip)
	baseName := strings.TrimSuffix(zipFile.Name, filepath.Ext(zipFile.Name))
	baseName, err = validateName(baseName)
	if err != nil || baseName == "" {
		baseName = "Archive extraite"
	}

	var rootFolder db.Folder
	targetName := baseName
	for attempt := 0; attempt < 20; attempt++ {
		if attempt > 0 {
			targetName = fmt.Sprintf("%s (%d)", baseName, attempt+1)
		}
		candidate := db.Folder{
			ID:       uuid.NewString(),
			UserID:   u.ID,
			ParentID: zipFile.FolderID,
			Name:     targetName,
		}
		if err := s.repo.CreateFolder(ctx, candidate); err == nil {
			rootFolder = candidate
			break
		} else if !errors.Is(err, db.ErrConflict) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du dossier d'extraction impossible"})
			return
		}
	}
	if rootFolder.ID == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "impossible de créer un dossier d'extraction unique"})
		return
	}

	var quotaLeft int64 = maxZipExtractTotalSize
	maxSingle := s.maxUploadBytes(ctx)
	if u.QuotaBytes != nil {
		if used, qErr := s.repo.UserUsedBytes(ctx, u.ID); qErr == nil {
			rem := *u.QuotaBytes - used
			if rem < quotaLeft {
				quotaLeft = rem
			}
		}
	}

	var totalExtracted int64
	extractedFiles := 0
	skipped := 0
	folderCache := map[string]string{"": rootFolder.ID}

	for _, entry := range zr.File {
		// Ignore les dossiers métadonnées macOS et liens symboliques
		rawPath := strings.ReplaceAll(entry.Name, "\\", "/")
		if strings.HasPrefix(rawPath, "__MACOSX/") || rawPath == "__MACOSX" {
			continue
		}
		if entry.Mode()&fs.ModeSymlink != 0 { // symlink
			skipped++
			continue
		}
		cleanParts := []string{}
		unsafe := false
		for _, seg := range strings.Split(rawPath, "/") {
			seg = strings.TrimSpace(seg)
			if seg == "" || seg == "." {
				continue
			}
			if seg == ".." {
				unsafe = true
				break
			}
			vSeg, vErr := validateName(seg)
			if vErr != nil {
				unsafe = true
				break
			}
			cleanParts = append(cleanParts, vSeg)
		}
		if unsafe || len(cleanParts) == 0 {
			skipped++
			continue
		}

		if entry.FileInfo().IsDir() {
			key := strings.Join(cleanParts, "/")
			if _, ok := folderCache[key]; !ok {
				if ensured, eErr := s.repo.EnsureFolderPath(ctx, u.ID, &rootFolder.ID, cleanParts); eErr == nil {
					folderCache[key] = ensured.ID
				}
			}
			continue
		}

		dirParts := cleanParts[:len(cleanParts)-1]
		fileName := cleanParts[len(cleanParts)-1]
		parentID := rootFolder.ID
		if len(dirParts) > 0 {
			dirKey := strings.Join(dirParts, "/")
			if cached, ok := folderCache[dirKey]; ok {
				parentID = cached
			} else {
				ensured, eErr := s.repo.EnsureFolderPath(ctx, u.ID, &rootFolder.ID, dirParts)
				if eErr != nil {
					skipped++
					continue
				}
				parentID = ensured.ID
				folderCache[dirKey] = parentID
			}
		}

		remaining := quotaLeft - totalExtracted
		if remaining <= 0 {
			skipped++
			continue
		}
		limit := maxSingle
		if remaining < limit {
			limit = remaining
		}

		entryRC, oErr := entry.Open()
		if oErr != nil {
			skipped++
			continue
		}
		head := make([]byte, 512)
		n, rErr := io.ReadFull(entryRC, head)
		if rErr != nil && !errors.Is(rErr, io.EOF) && !errors.Is(rErr, io.ErrUnexpectedEOF) {
			_ = entryRC.Close()
			skipped++
			continue
		}
		head = head[:n]
		mimeType := detectMime(fileName, head)

		storageKey := uuid.NewString()
		putRes, pErr := s.store.Put(ctx, storageKey, io.MultiReader(bytes.NewReader(head), entryRC), limit)
		_ = entryRC.Close()
		if pErr != nil {
			_ = s.store.Delete(ctx, storageKey)
			skipped++
			continue
		}

		if _, blocked := s.scanUploadedBlob(ctx, r, u, fileName, storageKey); blocked {
			_ = s.store.Delete(ctx, storageKey)
			skipped++
			continue
		}

		pid := parentID
		rec := db.FileRecord{
			ID:         uuid.NewString(),
			UserID:     u.ID,
			FolderID:   &pid,
			StorageKey: storageKey,
			Name:       fileName,
			Size:       putRes.Size,
			MimeType:   mimeType,
			SHA256:     putRes.SHA256,
		}
		if cErr := s.repo.CreateFile(ctx, rec); cErr != nil {
			_ = s.store.Delete(ctx, storageKey)
			skipped++
			continue
		}
		totalExtracted += putRes.Size
		extractedFiles++
	}

	uid := u.ID
	s.audit(r, &uid, u.Username, "file.extract_zip", fmt.Sprintf("%s -> %s (%d fichiers)", zipFile.Name, rootFolder.Name, extractedFiles), true)
	writeJSON(w, http.StatusCreated, map[string]any{
		"folder":         rootFolder,
		"extractedFiles": extractedFiles,
		"skipped":        skipped,
	})
}

/* ---------- Tags colorés ---------- */

var allowedTagColors = map[string]bool{
	"sky": true, "emerald": true, "amber": true, "rose": true,
	"violet": true, "cyan": true, "indigo": true, "slate": true,
}

func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	tags, err := s.repo.ListUserTags(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des tags impossible"})
		return
	}
	links, err := s.repo.ListUserFileTagLinks(r.Context(), u.ID)
	if err != nil {
		links = map[string][]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tags":     tags,
		"fileTags": links,
	})
}

func (s *Server) handleCreateTag(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	name := strings.TrimSpace(body.Name)
	if len(name) < 1 || len(name) > 32 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom du tag : 1 à 32 caractères"})
		return
	}
	color := strings.TrimSpace(body.Color)
	if !allowedTagColors[color] {
		color = "sky"
	}
	tag := db.FileTag{
		ID:     uuid.NewString(),
		UserID: u.ID,
		Name:   name,
		Color:  color,
	}
	if err := s.repo.CreateTag(r.Context(), tag); err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "un tag de ce nom existe déjà"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du tag impossible"})
		return
	}
	writeJSON(w, http.StatusCreated, tag)
}

func (s *Server) handleDeleteTag(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant tag invalide"})
		return
	}
	if err := s.repo.DeleteTag(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "tag introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleSetFileTags(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant fichier invalide"})
		return
	}
	var body struct {
		TagIDs []string `json:"tagIds"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if err := s.repo.SetFileTags(r.Context(), u.ID, id, body.TagIDs); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour des tags impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tagIds": body.TagIDs})
}

/* ---------- Historique de versions ---------- */

func (s *Server) handleListFileVersions(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant fichier invalide"})
		return
	}
	f, err := s.repo.GetFile(r.Context(), u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	versions, err := s.repo.ListFileVersions(r.Context(), u.ID, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de l'historique impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"file":     f,
		"versions": versions,
	})
}

func (s *Server) handleRestoreFileVersion(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	verID := r.PathValue("verId")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant fichier invalide"})
		return
	}
	if _, err := uuid.Parse(verID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant version invalide"})
		return
	}

	cur, err := s.repo.GetFile(ctx, u.ID, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
		return
	}
	ver, err := s.repo.GetFileVersion(ctx, u.ID, id, verID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "version introuvable"})
		return
	}

	// Duplique le blob de la version pour que l'historique reste intact et indépendant
	src, _, err := s.store.Get(ctx, ver.StorageKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de la version impossible"})
		return
	}
	newKey := uuid.NewString()
	putRes, err := s.store.Put(ctx, newKey, src, s.maxUploadBytes(ctx))
	_ = src.Close()
	if err != nil {
		if errors.Is(err, storage.ErrTooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "version trop volumineuse"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "restauration impossible"})
		return
	}

	oldKey, updated, err := s.repo.UpdateFileContent(ctx, u.ID, id, newKey, putRes.Size, putRes.SHA256)
	if err != nil {
		_ = s.store.Delete(ctx, newKey)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	// Sauvegarde l'état précédent comme nouvelle version (pour pouvoir annuler la restauration)
	s.archiveFileVersion(ctx, u.ID, cur, oldKey)

	uid := u.ID
	s.audit(r, &uid, u.Username, "file.version_restore", updated.Name, true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDownloadFileVersion(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	verID := r.PathValue("verId")
	f, err := s.repo.GetFile(r.Context(), u.ID, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
		return
	}
	ver, err := s.repo.GetFileVersion(r.Context(), u.ID, id, verID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "version introuvable"})
		return
	}
	rc, info, err := s.store.Get(r.Context(), ver.StorageKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture impossible"})
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeHeaderFilename(f.Name)))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, f.Name, info.ModTime, rc)
}

func (s *Server) handleDeleteFileVersion(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	verID := r.PathValue("verId")
	key, err := s.repo.DeleteFileVersion(r.Context(), u.ID, id, verID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "version introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	if key != "" {
		_ = s.store.Delete(r.Context(), key)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func sanitizeHeaderFilename(name string) string {
	name = strings.ReplaceAll(name, `"`, "'")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	return name
}
