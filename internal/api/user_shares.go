package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

func (s *Server) handleUserDirectory(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	users, err := s.repo.ListUserDirectory(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de l'annuaire impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleListUserSharesSent(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	shares, err := s.repo.ListUserSharesSent(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des partages impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": shares})
}

func (s *Server) handleCreateUserShare(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	var body struct {
		Kind        string `json:"kind"` // "file" | "folder"
		ID          string `json:"id"`
		RecipientID string `json:"recipientId"`
		Permission  string `json:"permission"` // "read" | "write"
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête invalide"})
		return
	}
	if body.Permission == "" {
		body.Permission = "read"
	}
	if body.Permission != "read" && body.Permission != "write" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "permission invalide (read ou write)"})
		return
	}
	if body.RecipientID == "" || body.RecipientID == u.ID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "destinataire invalide"})
		return
	}
	if _, err := uuid.Parse(body.RecipientID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant destinataire invalide"})
		return
	}
	recipient, err := s.repo.GetUserByID(ctx, body.RecipientID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "utilisateur destinataire introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	if _, err := uuid.Parse(body.ID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de cible invalide"})
		return
	}

	rec := db.UserShare{
		ID:                uuid.NewString(),
		OwnerID:           u.ID,
		OwnerUsername:     u.Username,
		RecipientID:       recipient.ID,
		RecipientUsername: recipient.Username,
		Kind:              body.Kind,
		Permission:        body.Permission,
		CreatedAt:         time.Now().Unix(),
	}

	switch body.Kind {
	case "folder":
		f, err := s.repo.GetFolder(ctx, u.ID, body.ID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		rec.FolderID = &f.ID
		rec.ItemName = f.Name
	case "file":
		f, err := s.repo.GetFile(ctx, u.ID, body.ID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		rec.FileID = &f.ID
		rec.ItemName = f.Name
		// Un fichier unique ne supporte que la lecture pour éviter l'écrasement concurrent
		rec.Permission = "read"
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type invalide (file ou folder)"})
		return
	}

	created, err := s.repo.CreateUserShare(ctx, rec)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du partage impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "user_share.create", created.ID, true)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateUserShare(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	shareID := r.PathValue("id")
	if _, err := uuid.Parse(shareID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}
	var body struct {
		Permission string `json:"permission"`
	}
	if err := readJSON(w, r, &body); err != nil || (body.Permission != "read" && body.Permission != "write") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "permission invalide (read ou write)"})
		return
	}
	if err := s.repo.UpdateUserSharePermission(r.Context(), u.ID, shareID, body.Permission); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "user_share.update", shareID, true)
	writeJSON(w, http.StatusOK, map[string]string{"permission": body.Permission})
}

func (s *Server) handleDeleteUserShare(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	shareID := r.PathValue("id")
	if _, err := uuid.Parse(shareID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}
	if err := s.repo.DeleteUserShare(r.Context(), u.ID, shareID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "user_share.delete", shareID, true)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleListSharedWithMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	shares, err := s.repo.ListUserSharesReceived(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des partages reçus impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": shares})
}

// resolveSharedSubfolder vérifie strictement que targetFolderID est égal à rootFolderID
// ou est un descendant de rootFolderID chez ownerID, et retourne les breadcrumbs tronqués à rootFolderID.
func (s *Server) resolveSharedSubfolder(ctx context.Context, ownerID, rootFolderID, targetFolderID string) ([]db.Folder, bool) {
	bc, err := s.repo.FolderBreadcrumbs(ctx, ownerID, targetFolderID)
	if err != nil {
		return nil, false
	}
	rootIdx := -1
	for i, f := range bc {
		if f.ID == rootFolderID {
			rootIdx = i
			break
		}
	}
	if rootIdx < 0 {
		return nil, false
	}
	return bc[rootIdx:], true
}

func (s *Server) handleSharedWithMeList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	shareID := r.PathValue("shareId")
	if _, err := uuid.Parse(shareID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de partage invalide"})
		return
	}
	sh, err := s.repo.GetUserShareForRecipient(ctx, u.ID, shareID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	if sh.Kind != "folder" || sh.FolderID == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ce partage ne concerne pas un dossier"})
		return
	}

	targetID := *sh.FolderID
	if raw := strings.TrimSpace(r.URL.Query().Get("folder_id")); raw != "" {
		if _, err := uuid.Parse(raw); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
			return
		}
		targetID = raw
	}

	breadcrumbs, ok := s.resolveSharedSubfolder(ctx, sh.OwnerID, *sh.FolderID, targetID)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "accès hors du dossier partagé interdit"})
		return
	}

	folders, err := s.repo.ListFolders(ctx, sh.OwnerID, &targetID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des dossiers impossible"})
		return
	}
	files, err := s.repo.ListFiles(ctx, sh.OwnerID, &targetID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des fichiers impossible"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"share":       sh,
		"folderId":    targetID,
		"breadcrumbs": breadcrumbs,
		"folders":     folders,
		"files":       files,
	})
}

func (s *Server) handleSharedWithMeDownload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	shareID := r.PathValue("shareId")
	if _, err := uuid.Parse(shareID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de partage invalide"})
		return
	}
	sh, err := s.repo.GetUserShareForRecipient(ctx, u.ID, shareID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	var fileRec db.FileRecord
	if sh.Kind == "file" && sh.FileID != nil {
		if qf := strings.TrimSpace(r.URL.Query().Get("file_id")); qf != "" && qf != *sh.FileID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "accès refusé"})
			return
		}
		f, err := s.repo.GetFile(ctx, sh.OwnerID, *sh.FileID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		fileRec = f
	} else if sh.Kind == "folder" && sh.FolderID != nil {
		fileID := strings.TrimSpace(r.URL.Query().Get("file_id"))
		if _, err := uuid.Parse(fileID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file_id requis"})
			return
		}
		f, err := s.repo.GetFile(ctx, sh.OwnerID, fileID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		if f.FolderID == nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "accès hors du dossier partagé interdit"})
			return
		}
		if _, ok := s.resolveSharedSubfolder(ctx, sh.OwnerID, *sh.FolderID, *f.FolderID); !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "accès hors du dossier partagé interdit"})
			return
		}
		fileRec = f
	} else {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage invalide"})
		return
	}

	rc, info, err := s.store.Get(ctx, fileRec.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "contenu introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture impossible"})
		return
	}
	defer rc.Close()

	inline := r.URL.Query().Get("inline") == "1"
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-cache")
	if inline {
		previewMime := resolvePreviewMIME(fileRec.Name, fileRec.MimeType)
		if previewMime == "" {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "aperçu non pris en charge"})
			return
		}
		w.Header().Set("Content-Type", previewMime)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": fileRec.Name}))
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'unsafe-inline'; sandbox")
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileRec.Name}))
	}

	http.ServeContent(w, r, fileRec.Name, info.ModTime, rc)
}

func (s *Server) handleSharedWithMeUpload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	shareID := r.PathValue("shareId")
	if _, err := uuid.Parse(shareID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de partage invalide"})
		return
	}
	sh, err := s.repo.GetUserShareForRecipient(ctx, u.ID, shareID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	if sh.Permission != "write" || sh.Kind != "folder" || sh.FolderID == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "ce partage est en lecture seule"})
		return
	}

	targetFolderID := *sh.FolderID
	if raw := strings.TrimSpace(r.URL.Query().Get("folder_id")); raw != "" {
		if _, err := uuid.Parse(raw); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
			return
		}
		if _, ok := s.resolveSharedSubfolder(ctx, sh.OwnerID, *sh.FolderID, raw); !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "accès hors du dossier partagé interdit"})
			return
		}
		targetFolderID = raw
	}

	owner, err := s.repo.GetUserByID(ctx, sh.OwnerID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "propriétaire introuvable"})
		return
	}

	maxBytes := s.maxUploadBytes(ctx)
	if owner.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, owner.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		rem := *owner.QuotaBytes - used
		if rem <= 0 {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "quota du propriétaire atteint"})
			return
		}
		if rem < maxBytes {
			maxBytes = rem
		}
	}

	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête multipart/form-data attendue"})
		return
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "aucun fichier fourni"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "flux multipart invalide"})
			return
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}

		rawName := filepath.Base(strings.TrimSpace(part.FileName()))
		cleanName, err := validateName(rawName)
		if err != nil {
			_ = part.Close()
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom de fichier invalide"})
			return
		}

		finalName := cleanName
		ext := filepath.Ext(cleanName)
		stem := strings.TrimSuffix(cleanName, ext)
		for i := 2; i <= 50; i++ {
			if _, err := s.repo.FindFileByName(ctx, owner.ID, &targetFolderID, finalName); errors.Is(err, db.ErrNotFound) {
				break
			}
			finalName = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}

		storageKey := uuid.NewString()
		putRes, err := s.store.Put(ctx, storageKey, part, maxBytes)
		_ = part.Close()
		if err != nil {
			if errors.Is(err, storage.ErrTooLarge) {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier trop volumineux"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
			return
		}

		if threat, blocked := s.scanUploadedBlob(ctx, r, owner, finalName, storageKey); blocked {
			_ = s.store.Delete(ctx, storageKey)
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "fichier refusé par l'antivirus (" + threat + ")"})
			return
		}

		mt := mime.TypeByExtension(strings.ToLower(ext))
		if mt == "" {
			mt = "application/octet-stream"
		}
		rec := db.FileRecord{
			ID:         uuid.NewString(),
			UserID:     owner.ID,
			FolderID:   &targetFolderID,
			Name:       finalName,
			Size:       putRes.Size,
			MimeType:   mt,
			SHA256:     putRes.SHA256,
			StorageKey: storageKey,
			CreatedAt:  time.Now().Unix(),
		}
		if err := s.repo.CreateFile(ctx, rec); err != nil {
			_ = s.store.Delete(ctx, storageKey)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement en base impossible"})
			return
		}
		s.notifySyncChange(owner.ID, &targetFolderID)
		s.audit(r, &u.ID, u.Username, "user_share.upload", rec.ID, true)
		writeJSON(w, http.StatusCreated, rec)
		return
	}
}
