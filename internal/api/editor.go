package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cloud/internal/db"
)

const maxEditableTextBytes = 2 << 20 // 2 Mo max dans l'éditeur texte intégré

func isEditableTextFile(name, mimeType string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if textPreviewExts[ext] || ext == ".html" || ext == ".htm" || ext == ".xml" || ext == ".svg" {
		return true
	}
	m := strings.ToLower(strings.TrimSpace(mimeType))
	return strings.HasPrefix(m, "text/") || m == "application/json" || m == "application/xml"
}

func readLargeTextJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		return errors.New("Content-Type application/json requis")
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(30 * time.Second))
	defer func() { _ = rc.SetReadDeadline(time.Time{}) }()

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEditableTextBytes+64*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// POST /api/v1/files/text — Crée un nouveau fichier texte ou Markdown directement.
func (s *Server) handleCreateTextFile(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	var body struct {
		FolderID *string `json:"folderId"`
		Name     string  `json:"name"`
		Content  string  `json:"content"`
	}
	if err := readLargeTextJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide ou contenu trop volumineux (2 Mo max)"})
		return
	}

	name, err := validateName(body.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !strings.Contains(name, ".") {
		name += ".md"
	}

	data := []byte(body.Content)
	if int64(len(data)) > maxEditableTextBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier texte limité à 2 Mo dans l'éditeur"})
		return
	}
	if !utf8.Valid(data) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "encodage UTF-8 requis"})
		return
	}

	var folderID *string
	if body.FolderID != nil && strings.TrimSpace(*body.FolderID) != "" {
		fid := strings.TrimSpace(*body.FolderID)
		if _, err := uuid.Parse(fid); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier cible invalide"})
			return
		}
		if _, err := s.repo.GetFolder(ctx, u.ID, fid); err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier cible introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		folderID = &fid
	}

	if u.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, u.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		if used+int64(len(data)) > *u.QuotaBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "quota de stockage atteint"})
			return
		}
	}

	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	mimeType := detectMime(name, head)
	if strings.HasSuffix(strings.ToLower(name), ".md") || strings.HasSuffix(strings.ToLower(name), ".markdown") {
		mimeType = "text/markdown"
	} else if mimeType == "application/octet-stream" {
		mimeType = "text/plain"
	}

	storageKey := uuid.NewString()
	putRes, err := s.store.Put(ctx, storageKey, bytes.NewReader(data), maxEditableTextBytes)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "écriture du fichier impossible"})
		return
	}
	if sig, blocked := s.scanUploadedBlob(ctx, r, u, name, storageKey); blocked {
		_ = s.store.Delete(ctx, storageKey)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error": "fichier bloqué par l'antivirus : " + sig,
		})
		return
	}

	rec := db.FileRecord{
		ID:         uuid.NewString(),
		UserID:     u.ID,
		FolderID:   folderID,
		StorageKey: storageKey,
		Name:       name,
		Size:       putRes.Size,
		MimeType:   mimeType,
		SHA256:     putRes.SHA256,
	}
	if err := s.repo.CreateFile(ctx, rec); err != nil {
		_ = s.store.Delete(ctx, storageKey)
		if errors.Is(err, db.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "un fichier de ce nom existe déjà dans ce dossier"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
		return
	}
	s.notifySyncChange(u.ID, rec.FolderID)
	writeJSON(w, http.StatusCreated, rec)
}

// PUT /api/v1/files/{id}/content — Met à jour atomiquement le contenu d'un fichier texte existant.
func (s *Server) handleUpdateFileContent(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de fichier invalide"})
		return
	}

	cur, err := s.repo.GetFile(ctx, u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	if !isEditableTextFile(cur.Name, cur.MimeType) {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "ce type de fichier n'est pas éditable en texte"})
		return
	}

	var body struct {
		Content string `json:"content"`
	}
	if err := readLargeTextJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide ou contenu trop volumineux (2 Mo max)"})
		return
	}

	data := []byte(body.Content)
	if int64(len(data)) > maxEditableTextBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier texte limité à 2 Mo dans l'éditeur"})
		return
	}
	if !utf8.Valid(data) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "encodage UTF-8 requis"})
		return
	}

	if u.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, u.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		delta := int64(len(data)) - cur.Size
		if used+delta > *u.QuotaBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "quota de stockage atteint"})
			return
		}
	}

	newKey := uuid.NewString()
	putRes, err := s.store.Put(ctx, newKey, bytes.NewReader(data), maxEditableTextBytes)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "écriture du fichier impossible"})
		return
	}
	if sig, blocked := s.scanUploadedBlob(ctx, r, u, cur.Name, newKey); blocked {
		_ = s.store.Delete(ctx, newKey)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error": "fichier bloqué par l'antivirus : " + sig,
		})
		return
	}

	oldKey, updated, err := s.repo.UpdateFileContent(ctx, u.ID, id, newKey, putRes.Size, putRes.SHA256)
	if err != nil {
		_ = s.store.Delete(ctx, newKey)
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour en base impossible"})
		return
	}

	if oldKey != "" && oldKey != newKey {
		// Conserve l'ancienne version dans l'historique (jusqu'à 10 versions par fichier)
		s.archiveFileVersion(ctx, u.ID, cur, oldKey)
		if s.thumbs != nil {
			s.thumbs.Delete(oldKey)
		}
	}
	s.notifySyncChange(u.ID, updated.FolderID)
	writeJSON(w, http.StatusOK, updated)
}
