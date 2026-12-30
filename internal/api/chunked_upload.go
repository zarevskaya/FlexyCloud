package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

const (
	defaultChunkSizeBytes         = 8 << 20  // 8 Mo par morceau
	minChunkSizeBytes             = 1 << 20  // 1 Mo min
	maxChunkSizeBytes             = 32 << 20 // 32 Mo max
	maxTotalChunks                = 2000
	maxActiveChunkSessionsPerUser = 20
)

type chunkUploadMeta struct {
	ID          string  `json:"id"`
	UserID      string  `json:"userId"`
	FolderID    *string `json:"folderId"`
	Name        string  `json:"name"`
	Size        int64   `json:"size"`
	ChunkSize   int64   `json:"chunkSize"`
	TotalChunks int     `json:"totalChunks"`
	CreatedAt   int64   `json:"createdAt"`
}

func (s *Server) chunkUploadsRoot() string {
	if strings.TrimSpace(s.cfg.DataDir) != "" {
		return filepath.Join(s.cfg.DataDir, "uploads")
	}
	return filepath.Join(os.TempDir(), "flexycloud-uploads")
}

func (s *Server) chunkUploadDir(userID, uploadID string) string {
	return filepath.Join(s.chunkUploadsRoot(), userID, uploadID)
}

func (s *Server) readChunkMeta(userID, uploadID string) (chunkUploadMeta, error) {
	if _, err := uuid.Parse(uploadID); err != nil {
		return chunkUploadMeta{}, errors.New("identifiant d'envoi invalide")
	}
	raw, err := os.ReadFile(filepath.Join(s.chunkUploadDir(userID, uploadID), "meta.json"))
	if err != nil {
		return chunkUploadMeta{}, err
	}
	var m chunkUploadMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return chunkUploadMeta{}, err
	}
	if m.UserID != userID || m.ID != uploadID {
		return chunkUploadMeta{}, errors.New("session d'envoi invalide")
	}
	return m, nil
}

func (s *Server) listReceivedChunks(dir string, total int) []int {
	out := make([]int, 0)
	for i := 0; i < total; i++ {
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("chunk-%06d.part", i))); err == nil {
			out = append(out, i)
		}
	}
	return out
}

// POST /api/v1/uploads/init
func (s *Server) handleChunkUploadInit(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	var body struct {
		UploadID  string  `json:"uploadId"`
		Name      string  `json:"name"`
		Size      int64   `json:"size"`
		FolderID  *string `json:"folderId"`
		ChunkSize int64   `json:"chunkSize"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}

	// Reprise d'une session existante si uploadId fourni
	if strings.TrimSpace(body.UploadID) != "" {
		if meta, err := s.readChunkMeta(u.ID, strings.TrimSpace(body.UploadID)); err == nil {
			dir := s.chunkUploadDir(u.ID, meta.ID)
			writeJSON(w, http.StatusOK, map[string]any{
				"uploadId":       meta.ID,
				"chunkSize":      meta.ChunkSize,
				"totalChunks":    meta.TotalChunks,
				"receivedChunks": s.listReceivedChunks(dir, meta.TotalChunks),
			})
			return
		}
	}

	if strings.ContainsAny(body.Name, `/\`) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom de fichier invalide"})
		return
	}
	name, err := validateName(body.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.Size < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "taille de fichier invalide"})
		return
	}

	maxBytes := s.maxUploadBytes(ctx)
	if body.Size > maxBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier supérieur à la limite autorisée"})
		return
	}
	if u.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, u.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "vérification du quota impossible"})
			return
		}
		if used+body.Size > *u.QuotaBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "quota de stockage dépassé"})
			return
		}
	}

	var folderID *string
	if body.FolderID != nil && strings.TrimSpace(*body.FolderID) != "" {
		fid := strings.TrimSpace(*body.FolderID)
		if _, err := uuid.Parse(fid); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
			return
		}
		if _, err := s.repo.GetFolder(ctx, u.ID, fid); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier cible introuvable"})
			return
		}
		folderID = &fid
	}

	chunkSize := body.ChunkSize
	if chunkSize < minChunkSizeBytes || chunkSize > maxChunkSizeBytes {
		chunkSize = defaultChunkSizeBytes
	}
	totalChunks := 1
	if body.Size > 0 {
		totalChunks = int((body.Size + chunkSize - 1) / chunkSize)
	}
	if totalChunks > maxTotalChunks {
		chunkSize = (body.Size + maxTotalChunks - 1) / maxTotalChunks
		totalChunks = int((body.Size + chunkSize - 1) / chunkSize)
	}

	// Limite le nombre de sessions d'upload chunké simultanées par utilisateur (anti épuisement disque)
	userRoot := filepath.Join(s.chunkUploadsRoot(), u.ID)
	if entries, err := os.ReadDir(userRoot); err == nil {
		active := 0
		for _, e := range entries {
			if e.IsDir() {
				active++
			}
		}
		if active >= maxActiveChunkSessionsPerUser {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop de sessions d'envoi simultanées en cours"})
			return
		}
	}

	uploadID := uuid.NewString()
	dir := s.chunkUploadDir(u.ID, uploadID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création session d'envoi impossible"})
		return
	}
	meta := chunkUploadMeta{
		ID:          uploadID,
		UserID:      u.ID,
		FolderID:    folderID,
		Name:        name,
		Size:        body.Size,
		ChunkSize:   chunkSize,
		TotalChunks: totalChunks,
		CreatedAt:   time.Now().Unix(),
	}
	rawMeta, _ := json.Marshal(meta)
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), rawMeta, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement session impossible"})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"uploadId":       uploadID,
		"chunkSize":      chunkSize,
		"totalChunks":    totalChunks,
		"receivedChunks": []int{},
	})
}

// PUT /api/v1/uploads/{id}/chunk/{index}
func (s *Server) handleChunkUploadPart(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	uploadID := r.PathValue("id")
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || idx < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "index de morceau invalide"})
		return
	}
	meta, err := s.readChunkMeta(u.ID, uploadID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "session d'envoi introuvable"})
		return
	}
	if idx >= meta.TotalChunks {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "index hors bornes"})
		return
	}

	dir := s.chunkUploadDir(u.ID, uploadID)
	partPath := filepath.Join(dir, fmt.Sprintf("chunk-%06d.part", idx))

	// Borne stricte de la taille du morceau en fonction de la taille déclarée (empêche le contournement via size=0)
	var maxPartBytes int64
	if meta.Size == 0 {
		maxPartBytes = 0
	} else {
		offset := int64(idx) * meta.ChunkSize
		remaining := meta.Size - offset
		if remaining < 0 {
			remaining = 0
		}
		maxPartBytes = meta.ChunkSize
		if remaining < maxPartBytes {
			maxPartBytes = remaining
		}
	}

	tmpFile, err := os.CreateTemp(dir, fmt.Sprintf("chunk-%06d-*.tmp", idx))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "écriture morceau impossible"})
		return
	}
	tmpPath := tmpFile.Name()
	written, copyErr := io.Copy(tmpFile, http.MaxBytesReader(w, r.Body, maxPartBytes))
	closeErr := tmpFile.Close()
	if copyErr != nil || closeErr != nil || written > maxPartBytes {
		_ = os.Remove(tmpPath)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "réception du morceau échouée"})
		return
	}
	if err := os.Rename(tmpPath, partPath); err != nil {
		_ = os.Remove(tmpPath)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "finalisation morceau impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"index": idx, "bytes": written})
}

type chunkStreamReader struct {
	dir   string
	total int
	cur   int
	file  *os.File
}

func (c *chunkStreamReader) Read(p []byte) (int, error) {
	for {
		if c.file == nil {
			if c.cur >= c.total {
				return 0, io.EOF
			}
			f, err := os.Open(filepath.Join(c.dir, fmt.Sprintf("chunk-%06d.part", c.cur)))
			if err != nil {
				return 0, err
			}
			c.file = f
		}
		n, err := c.file.Read(p)
		if n > 0 {
			return n, nil
		}
		if errors.Is(err, io.EOF) {
			_ = c.file.Close()
			c.file = nil
			c.cur++
			continue
		}
		return 0, err
	}
}

func (c *chunkStreamReader) Close() error {
	if c.file != nil {
		err := c.file.Close()
		c.file = nil
		return err
	}
	return nil
}

// POST /api/v1/uploads/{id}/complete
func (s *Server) handleChunkUploadComplete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	uploadID := r.PathValue("id")
	lockKey := u.ID + ":" + uploadID
	if _, loaded := s.chunkCompleting.LoadOrStore(lockKey, struct{}{}); loaded {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "finalisation déjà en cours"})
		return
	}
	defer s.chunkCompleting.Delete(lockKey)

	meta, err := s.readChunkMeta(u.ID, uploadID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "session d'envoi introuvable"})
		return
	}
	dir := s.chunkUploadDir(u.ID, uploadID)
	var actualTotal int64
	for i := 0; i < meta.TotalChunks; i++ {
		info, err := os.Stat(filepath.Join(dir, fmt.Sprintf("chunk-%06d.part", i)))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("morceau %d manquant", i)})
			return
		}
		actualTotal += info.Size()
	}

	maxBytes := s.maxUploadBytes(ctx)
	if actualTotal > maxBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier trop volumineux"})
		return
	}
	if u.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, u.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "vérification quota impossible"})
			return
		}
		remaining := *u.QuotaBytes - used
		if remaining < 0 || actualTotal > remaining {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "quota de stockage dépassé"})
			return
		}
		if remaining > 0 && remaining < maxBytes {
			maxBytes = remaining
		}
	}

	stream := &chunkStreamReader{dir: dir, total: meta.TotalChunks}
	defer stream.Close()

	head := make([]byte, 512)
	nHead, readErr := io.ReadFull(stream, head)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "assemblage échoué"})
		return
	}
	head = head[:nHead]
	mimeType := detectMime(meta.Name, head)

	storageKey := uuid.NewString()
	putRes, putErr := s.store.Put(ctx, storageKey, io.MultiReader(bytes.NewReader(head), stream), maxBytes)
	_ = stream.Close()
	if putErr != nil {
		if errors.Is(putErr, storage.ErrTooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier trop volumineux ou quota dépassé"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "écriture du fichier impossible"})
		return
	}

	if sig, blocked := s.scanUploadedBlob(ctx, r, u, meta.Name, storageKey); blocked {
		_ = s.store.Delete(ctx, storageKey)
		_ = os.RemoveAll(dir)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error": "fichier bloqué par l'antivirus : " + sig,
		})
		return
	}

	rec := db.FileRecord{
		ID:         uuid.NewString(),
		UserID:     u.ID,
		FolderID:   meta.FolderID,
		StorageKey: storageKey,
		Name:       meta.Name,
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
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement en base impossible"})
		return
	}
	_ = os.RemoveAll(dir)
	s.notifySyncChange(u.ID, rec.FolderID)
	writeJSON(w, http.StatusCreated, rec)
}

// DELETE /api/v1/uploads/{id}
func (s *Server) handleChunkUploadAbort(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	uploadID := r.PathValue("id")
	if _, err := uuid.Parse(uploadID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}
	_ = os.RemoveAll(s.chunkUploadDir(u.ID, uploadID))
	writeJSON(w, http.StatusOK, map[string]bool{"aborted": true})
}

// cleanupStaleChunkUploads supprime les sessions d'envoi incomplètes de plus de 24 h.
func (s *Server) cleanupStaleChunkUploads(_ context.Context, now time.Time) {
	root := s.chunkUploadsRoot()
	users, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := now.Add(-24 * time.Hour)
	for _, uEntry := range users {
		if !uEntry.IsDir() {
			continue
		}
		uDir := filepath.Join(root, uEntry.Name())
		sessions, err := os.ReadDir(uDir)
		if err != nil {
			continue
		}
		for _, sess := range sessions {
			if !sess.IsDir() {
				continue
			}
			if info, err := sess.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.RemoveAll(filepath.Join(uDir, sess.Name()))
			}
		}
	}
}
