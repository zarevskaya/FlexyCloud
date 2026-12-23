package api

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

// validateName rejette toute tentative de path traversal ou caractère de contrôle.
func validateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len(name) > 255 {
		return "", errors.New("nom invalide (1 à 255 caractères)")
	}
	if name == "." || name == ".." {
		return "", errors.New("nom interdit")
	}
	for _, r := range name {
		if r == '/' || r == '\\' || r == 0 || unicode.IsControl(r) {
			return "", errors.New("le nom contient des caractères interdits")
		}
	}
	return name, nil
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	var folderID *string
	var curFolder *db.Folder
	breadcrumbs := []db.Folder{}

	if rawID := strings.TrimSpace(r.URL.Query().Get("folder_id")); rawID != "" {
		if _, err := uuid.Parse(rawID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
			return
		}
		f, err := s.repo.GetFolder(ctx, u.ID, rawID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		folderID = &f.ID
		curFolder = &f
		bc, err := s.repo.FolderBreadcrumbs(ctx, u.ID, f.ID)
		if err == nil {
			breadcrumbs = bc
		}
	}

	folders, err := s.repo.ListFolders(ctx, u.ID, folderID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des dossiers impossible"})
		return
	}
	files, err := s.repo.ListFiles(ctx, u.ID, folderID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des fichiers impossible"})
		return
	}
	used, err := s.repo.UserUsedBytes(ctx, u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	trashCount, _ := s.repo.TrashCount(ctx, u.ID)
	starredCount, _ := s.repo.StarredCount(ctx, u.ID)
	diskTotal, diskFree := s.diskSpace()

	writeJSON(w, http.StatusOK, map[string]any{
		"folder":         curFolder,
		"breadcrumbs":    breadcrumbs,
		"folders":        folders,
		"files":          files,
		"usedBytes":      used,
		"quotaBytes":     u.QuotaBytes,
		"diskTotalBytes": diskTotal,
		"diskFreeBytes":  diskFree,
		"trashCount":     trashCount,
		"starredCount":   starredCount,
	})
}

func validateFolderColor(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	c := strings.ToLower(strings.TrimSpace(*raw))
	if c == "" {
		return nil, nil
	}
	switch c {
	case "amber", "sky", "violet", "emerald", "rose", "cyan", "slate":
		return &c, nil
	default:
		return nil, errors.New("couleur de dossier invalide")
	}
}

func (s *Server) handleCreateFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parentId"`
		Color    *string `json:"color"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	name, err := validateName(body.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	colorVal, err := validateFolderColor(body.Color)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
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

	folder := db.Folder{
		ID:       uuid.NewString(),
		UserID:   u.ID,
		ParentID: parentID,
		Name:     name,
		Color:    colorVal,
	}
	if err := s.repo.CreateFolder(r.Context(), folder); err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier parent introuvable"})
		case errors.Is(err, db.ErrConflict):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "un dossier de ce nom existe déjà ici"})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du dossier impossible"})
		}
		return
	}
	writeJSON(w, http.StatusCreated, folder)
}

func (s *Server) handleDeleteFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
		return
	}
	n, err := s.repo.TrashFolderTree(r.Context(), u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à la corbeille impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trashed": true, "filesTrashed": n})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	var folderID *string
	if rawID := strings.TrimSpace(r.URL.Query().Get("folder_id")); rawID != "" {
		if _, err := uuid.Parse(rawID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier cible invalide"})
			return
		}
		if _, err := s.repo.GetFolder(ctx, u.ID, rawID); err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier cible introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		folderID = &rawID
	}

	// Calcul de la taille maximale autorisée (limite globale + quota éventuel de l'utilisateur)
	maxBytes := s.maxUploadBytes(r.Context())
	if u.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, u.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		remaining := *u.QuotaBytes - used
		if remaining <= 0 {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "quota de stockage atteint"})
			return
		}
		if remaining < maxBytes {
			maxBytes = remaining
		}
	}

	// Streaming pur via MultipartReader : aucun fichier chargé en RAM.
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête multipart/form-data attendue"})
		return
	}

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "aucun champ « file » dans la requête"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "flux multipart invalide"})
			return
		}
		if part.FormName() == "folder_id" && folderID == nil {
			raw, _ := io.ReadAll(io.LimitReader(part, 64))
			_ = part.Close()
			fid := strings.TrimSpace(string(raw))
			if fid != "" {
				if _, err := uuid.Parse(fid); err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier cible invalide"})
					return
				}
				if _, err := s.repo.GetFolder(ctx, u.ID, fid); err != nil {
					writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier cible introuvable"})
					return
				}
				folderID = &fid
			}
			continue
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}

		// Sécurité : on inspecte le paramètre brut avant que Go ne fasse filepath.Base,
		// afin de rejeter explicitement toute tentative de path traversal (../, \, /).
		rawName := part.FileName()
		if _, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition")); err == nil {
			if fn, ok := params["filename"]; ok {
				rawName = fn
			}
		}
		if strings.ContainsAny(rawName, `/\`) {
			_ = part.Close()
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom de fichier invalide"})
			return
		}
		name, err := validateName(rawName)
		if err != nil {
			_ = part.Close()
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		// Détection MIME sur les 512 premiers octets sans casser le streaming
		head := make([]byte, 512)
		n, readErr := io.ReadFull(part, head)
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			_ = part.Close()
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "lecture du fichier échouée"})
			return
		}
		head = head[:n]
		mimeType := detectMime(name, head)

		storageKey := uuid.NewString()
		putRes, putErr := s.store.Put(ctx, storageKey, io.MultiReader(bytes.NewReader(head), part), maxBytes)
		_ = part.Close()
		if putErr != nil {
			if errors.Is(putErr, storage.ErrTooLarge) {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier trop volumineux ou quota dépassé"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "écriture du fichier impossible"})
			return
		}

		// Analyse antivirus optionnelle (ClamAV) à l'envoi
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
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement en base impossible"})
			return
		}
		s.notifySyncChange(u.ID, rec.FolderID)
		writeJSON(w, http.StatusCreated, rec)
		return
	}
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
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

	// Sécurité : toujours en téléchargement (jamais d'exécution HTML/SVG dans l'origine de l'app).
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": rec.Name})
	if cd == "" {
		cd = "attachment"
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("ETag", `"`+rec.SHA256+`"`)
	w.Header().Set("Cache-Control", "private, no-cache")

	// http.ServeContent gère nativement le streaming io.Copy ET les requêtes HTTP Range (reprise/vidéo).
	http.ServeContent(w, r, rec.Name, info.ModTime, rc)
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de fichier invalide"})
		return
	}
	if err := s.repo.TrashFile(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à la corbeille impossible"})
		return
	}
	s.notifySyncChange(u.ID, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"trashed": true})
}

func detectMime(name string, head []byte) string {
	if ext := strings.ToLower(filepath.Ext(name)); ext != "" {
		if t := mime.TypeByExtension(ext); t != "" {
			if i := strings.IndexByte(t, ';'); i >= 0 {
				t = strings.TrimSpace(t[:i])
			}
			return t
		}
	}
	if len(head) == 0 {
		return "application/octet-stream"
	}
	t := http.DetectContentType(head)
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return t
}
