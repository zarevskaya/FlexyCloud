package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
	"cloud/internal/storage"
)

func dropCookieName(dropID string) string {
	short := strings.ReplaceAll(dropID, "-", "")
	if len(short) > 12 {
		short = short[:12]
	}
	return "cdrp_" + short
}

func computeDropUnlockMAC(passwordHash, token string) string {
	mac := hmac.New(sha256.New, []byte(passwordHash))
	_, _ = mac.Write([]byte("drop-unlock:" + token))
	return hex.EncodeToString(mac.Sum(nil))
}

func isDropUnlocked(r *http.Request, d db.DropLink) bool {
	if !d.HasPassword || d.PasswordHash == nil {
		return true
	}
	c, err := r.Cookie(dropCookieName(d.ID))
	if err != nil {
		return false
	}
	expected := computeDropUnlockMAC(*d.PasswordHash, d.Token)
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(expected)) == 1
}

/* ---------- Gestion des liens de dépôt (propriétaire connecté) ---------- */

func (s *Server) handleListDrops(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	drops, err := s.repo.ListUserDropLinks(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des liens de dépôt impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleCreateDrop(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		FolderID      *string `json:"folderId"`
		Title         string  `json:"title"`
		Password      string  `json:"password"`
		ExpiresInHours *int   `json:"expiresInHours"`
		MaxFiles      *int    `json:"maxFiles"`
		MaxTotalMB    *int    `json:"maxTotalMB"`
		MaxFileMB     *int    `json:"maxFileMB"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}

	title := sanitizeBrandText(body.Title, 80)
	if title == "" {
		title = "Dépôt de fichiers"
	}

	d := db.DropLink{
		ID:         uuid.NewString(),
		UserID:     u.ID,
		Title:      title,
		FolderName: "Racine",
	}

	if body.FolderID != nil && strings.TrimSpace(*body.FolderID) != "" {
		fid := strings.TrimSpace(*body.FolderID)
		if _, err := uuid.Parse(fid); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de dossier invalide"})
			return
		}
		f, err := s.repo.GetFolder(r.Context(), u.ID, fid)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier cible introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		d.FolderID = &f.ID
		d.FolderName = f.Name
	}

	if body.Password != "" {
		if len(body.Password) < 4 || len(body.Password) > 128 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe de dépôt : 4 à 128 caractères"})
			return
		}
		hash, err := auth.HashPassword(body.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		d.PasswordHash = &hash
		d.HasPassword = true
	}

	if body.ExpiresInHours != nil && *body.ExpiresInHours > 0 {
		hrs := *body.ExpiresInHours
		if hrs > 24*365 {
			hrs = 24 * 365
		}
		exp := time.Now().Add(time.Duration(hrs) * time.Hour).Unix()
		d.ExpiresAt = &exp
	}

	if body.MaxFiles != nil && *body.MaxFiles > 0 {
		mf := *body.MaxFiles
		if mf > 5000 {
			mf = 5000
		}
		d.MaxFiles = &mf
	}

	if body.MaxTotalMB != nil && *body.MaxTotalMB > 0 {
		mt := int64(*body.MaxTotalMB) << 20
		d.MaxTotalBytes = &mt
	}

	if body.MaxFileMB != nil && *body.MaxFileMB > 0 {
		mf := int64(*body.MaxFileMB) << 20
		d.MaxFileBytes = &mf
	}

	tok, err := generateShareToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération du jeton impossible"})
		return
	}
	d.Token = tok
	d.CreatedAt = time.Now().Unix()

	if err := s.repo.CreateDropLink(r.Context(), d); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du lien de dépôt impossible"})
		return
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "drop.create", d.Title, true)
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleDeleteDrop(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de lien invalide"})
		return
	}
	if err := s.repo.DeleteDropLink(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "lien de dépôt introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "drop.revoke", id, true)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

/* ---------- Accès public au dépôt (boîte aveugle sécurisée) ---------- */

func (s *Server) resolveActiveDrop(w http.ResponseWriter, r *http.Request) (db.DropLink, bool) {
	token := strings.TrimSpace(r.PathValue("token"))
	if !shareTokenRe.MatchString(token) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "lien de dépôt introuvable"})
		return db.DropLink{}, false
	}
	d, err := s.repo.GetDropLinkByToken(r.Context(), token)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "lien de dépôt introuvable"})
		return db.DropLink{}, false
	}
	if d.ExpiresAt != nil && time.Now().Unix() >= *d.ExpiresAt {
		writeJSON(w, http.StatusGone, map[string]string{"error": "ce lien de dépôt a expiré"})
		return db.DropLink{}, false
	}
	if d.MaxFiles != nil && d.UploadedCount >= *d.MaxFiles {
		writeJSON(w, http.StatusGone, map[string]string{"error": "le nombre maximal de fichiers pour ce dépôt est atteint"})
		return db.DropLink{}, false
	}
	if d.MaxTotalBytes != nil && d.UploadedBytes >= *d.MaxTotalBytes {
		writeJSON(w, http.StatusGone, map[string]string{"error": "la capacité maximale de ce dépôt est atteinte"})
		return db.DropLink{}, false
	}
	return d, true
}

func (s *Server) handlePublicDropInfo(w http.ResponseWriter, r *http.Request) {
	d, ok := s.resolveActiveDrop(w, r)
	if !ok {
		return
	}
	unlocked := isDropUnlocked(r, d)
	maxFile := s.maxUploadBytes(r.Context())
	if d.MaxFileBytes != nil && *d.MaxFileBytes < maxFile {
		maxFile = *d.MaxFileBytes
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"title":         d.Title,
		"hasPassword":   d.HasPassword,
		"unlocked":      unlocked,
		"expiresAt":     d.ExpiresAt,
		"maxFiles":      d.MaxFiles,
		"uploadedCount": d.UploadedCount,
		"maxTotalBytes": d.MaxTotalBytes,
		"uploadedBytes": d.UploadedBytes,
		"maxFileBytes":  maxFile,
	})
}

func (s *Server) handlePublicDropUnlock(w http.ResponseWriter, r *http.Request) {
	d, ok := s.resolveActiveDrop(w, r)
	if !ok {
		return
	}
	if !d.HasPassword || d.PasswordHash == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"unlocked": true})
		return
	}
	key := "drop-unlock:" + s.clientIP(r) + ":" + d.ID
	if !s.limiter.Reserve(key) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop de tentatives, réessayez plus tard"})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release(key)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête invalide"})
		return
	}
	if !auth.VerifyPassword(body.Password, *d.PasswordHash) {
		uid := d.UserID
		s.audit(r, &uid, "public", "drop.unlock", d.ID, false)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe incorrect"})
		return
	}
	s.limiter.Clear(key)
	uid := d.UserID
	s.audit(r, &uid, "public", "drop.unlock", d.ID, true)
	http.SetCookie(w, &http.Cookie{
		Name:     dropCookieName(d.ID),
		Value:    computeDropUnlockMAC(*d.PasswordHash, d.Token),
		Path:     "/api/v1/public/drops/" + d.Token,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isHTTPS(r),
		MaxAge:   86400,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"unlocked": true})
}

func (s *Server) handlePublicDropUpload(w http.ResponseWriter, r *http.Request) {
	d, ok := s.resolveActiveDrop(w, r)
	if !ok {
		return
	}
	if !isDropUnlocked(r, d) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe requis pour déposer des fichiers"})
		return
	}

	ctx := r.Context()
	owner, err := s.repo.GetUserByID(ctx, d.UserID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "lien de dépôt introuvable"})
		return
	}

	// Vérifie que le dossier cible existe toujours si renseigné
	if d.FolderID != nil {
		if _, err := s.repo.GetFolder(ctx, owner.ID, *d.FolderID); err != nil {
			writeJSON(w, http.StatusGone, map[string]string{"error": "le dossier de destination n'existe plus"})
			return
		}
	}

	// Plafond effectif pour ce fichier : min(global, lien maxFile, lien restant, quota propriétaire restant)
	maxBytes := s.maxUploadBytes(ctx)
	if d.MaxFileBytes != nil && *d.MaxFileBytes < maxBytes {
		maxBytes = *d.MaxFileBytes
	}
	if d.MaxTotalBytes != nil {
		rem := *d.MaxTotalBytes - d.UploadedBytes
		if rem <= 0 {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "la capacité maximale de ce dépôt est atteinte"})
			return
		}
		if rem < maxBytes {
			maxBytes = rem
		}
	}
	if owner.QuotaBytes != nil {
		used, err := s.repo.UserUsedBytes(ctx, owner.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		rem := *owner.QuotaBytes - used
		if rem <= 0 {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "espace de stockage du destinataire insuffisant"})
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

		// Évite toute collision / écrasement d'un fichier existant
		finalName := cleanName
		ext := filepath.Ext(cleanName)
		stem := strings.TrimSuffix(cleanName, ext)
		for i := 2; i <= 50; i++ {
			if _, err := s.repo.FindFileByName(ctx, owner.ID, d.FolderID, finalName); errors.Is(err, db.ErrNotFound) {
				break
			}
			finalName = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}

		storageKey := uuid.NewString()
		putRes, err := s.store.Put(ctx, storageKey, part, maxBytes)
		_ = part.Close()
		if err != nil {
			if errors.Is(err, storage.ErrTooLarge) {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier trop volumineux pour ce dépôt"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement du fichier impossible"})
			return
		}

		// Scan ClamAV si activé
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
			FolderID:   d.FolderID,
			Name:       finalName,
			StorageKey: storageKey,
			Size:       putRes.Size,
			MimeType:   mt,
			SHA256:     putRes.SHA256,
			CreatedAt:  time.Now().Unix(),
		}
		if err := s.repo.CreateFile(ctx, rec); err != nil {
			_ = s.store.Delete(ctx, storageKey)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement en base impossible"})
			return
		}
		_ = s.repo.RecordDropUpload(ctx, d.ID, putRes.Size)
		s.notifySyncChange(owner.ID, rec.FolderID)
		uid := owner.ID
		s.audit(r, &uid, "drop:"+d.Title, "drop.upload", finalName, true)
		writeJSON(w, http.StatusCreated, map[string]any{
			"name": finalName,
			"size": putRes.Size,
		})
		return
	}
}
