package api

import (
	"archive/zip"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
	"cloud/internal/storage"
)

var shareTokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{20,64}$`)

func generateShareToken() (string, error) {
	b := make([]byte, 24) // 192 bits d'entropie
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func shareCookieName(shareID string) string {
	short := strings.ReplaceAll(shareID, "-", "")
	if len(short) > 12 {
		short = short[:12]
	}
	return "csh_" + short
}

func computeShareUnlockMAC(passwordHash, token string) string {
	mac := hmac.New(sha256.New, []byte(passwordHash))
	_, _ = mac.Write([]byte("share-unlock:" + token))
	return hex.EncodeToString(mac.Sum(nil))
}

func isShareUnlocked(r *http.Request, sh db.Share) bool {
	if !sh.HasPassword || sh.PasswordHash == nil {
		return true
	}
	c, err := r.Cookie(shareCookieName(sh.ID))
	if err != nil {
		return false
	}
	expected := computeShareUnlockMAC(*sh.PasswordHash, sh.Token)
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(expected)) == 1
}

/* ---------- Gestion des partages (propriétaire connecté) ---------- */

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	shares, err := s.repo.ListUserShares(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des partages impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": shares})
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		Kind           string  `json:"kind"`
		ID             string  `json:"id"`
		Password       string  `json:"password"`
		ExpiresInHours *int    `json:"expiresInHours"`
		MaxDownloads   *int    `json:"maxDownloads"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if _, err := uuid.Parse(body.ID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant invalide"})
		return
	}

	sh := db.Share{
		ID:     uuid.NewString(),
		UserID: u.ID,
	}

	switch body.Kind {
	case "file":
		f, err := s.repo.GetFile(r.Context(), u.ID, body.ID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		sh.FileID = &f.ID
		sh.Kind = "file"
		sh.ItemName = f.Name
		sh.ItemSize = f.Size
	case "folder":
		f, err := s.repo.GetFolder(r.Context(), u.ID, body.ID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		sh.FolderID = &f.ID
		sh.Kind = "folder"
		sh.ItemName = f.Name
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type attendu : file ou folder"})
		return
	}

	if body.Password != "" {
		if len(body.Password) < 4 || len(body.Password) > 128 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "le mot de passe de partage doit contenir 4 à 128 caractères"})
			return
		}
		h, err := auth.HashPassword(body.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
			return
		}
		sh.PasswordHash = &h
		sh.HasPassword = true
	}

	if body.ExpiresInHours != nil && *body.ExpiresInHours > 0 {
		if *body.ExpiresInHours > 24*365*5 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "durée d'expiration trop longue"})
			return
		}
		exp := time.Now().Add(time.Duration(*body.ExpiresInHours) * time.Hour).Unix()
		sh.ExpiresAt = &exp
	}

	if body.MaxDownloads != nil && *body.MaxDownloads > 0 {
		if *body.MaxDownloads > 100000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limite de téléchargements invalide"})
			return
		}
		sh.MaxDownloads = body.MaxDownloads
	}

	tok, err := generateShareToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération du lien impossible"})
		return
	}
	sh.Token = tok
	sh.CreatedAt = time.Now().Unix()

	if err := s.repo.CreateShare(r.Context(), sh); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du partage impossible"})
		return
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "share.create", sh.ItemName, true)
	writeJSON(w, http.StatusCreated, sh)
}

func (s *Server) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de partage invalide"})
		return
	}
	if err := s.repo.DeleteShare(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "révocation impossible"})
		return
	}
	uid := u.ID
	s.audit(r, &uid, u.Username, "share.revoke", id, true)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

/* ---------- Accès public aux liens de partage ---------- */

func (s *Server) resolveActiveShare(w http.ResponseWriter, r *http.Request) (db.Share, bool) {
	token := strings.TrimSpace(r.PathValue("token"))
	if !shareTokenRe.MatchString(token) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "lien de partage introuvable"})
		return db.Share{}, false
	}
	sh, err := s.repo.GetShareByToken(r.Context(), token)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "lien de partage introuvable"})
		return db.Share{}, false
	}
	if sh.ExpiresAt != nil && time.Now().Unix() >= *sh.ExpiresAt {
		writeJSON(w, http.StatusGone, map[string]string{"error": "ce lien de partage a expiré"})
		return db.Share{}, false
	}
	if sh.MaxDownloads != nil && sh.Downloads >= *sh.MaxDownloads {
		writeJSON(w, http.StatusGone, map[string]string{"error": "la limite de téléchargements de ce lien a été atteinte"})
		return db.Share{}, false
	}
	return sh, true
}

func (s *Server) handlePublicShareInfo(w http.ResponseWriter, r *http.Request) {
	sh, ok := s.resolveActiveShare(w, r)
	if !ok {
		return
	}
	unlocked := isShareUnlocked(r, sh)

	resp := map[string]any{
		"kind":         sh.Kind,
		"hasPassword":  sh.HasPassword,
		"unlocked":     unlocked,
		"expiresAt":    sh.ExpiresAt,
		"downloads":    sh.Downloads,
		"maxDownloads": sh.MaxDownloads,
	}

	if sh.Kind == "file" && sh.FileID != nil {
		f, err := s.repo.GetFile(r.Context(), sh.UserID, *sh.FileID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier partagé introuvable"})
			return
		}
		resp["name"] = f.Name
		if unlocked {
			resp["size"] = f.Size
			resp["mimeType"] = f.MimeType
			resp["canPreview"] = resolvePreviewMIME(f.Name, f.MimeType) != ""
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	if sh.Kind == "folder" && sh.FolderID != nil {
		folder, err := s.repo.GetFolder(r.Context(), sh.UserID, *sh.FolderID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier partagé introuvable"})
			return
		}
		resp["name"] = folder.Name
		if unlocked {
			files, relByFile, err := s.repo.ListFolderTreeFiles(r.Context(), sh.UserID, folder.ID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture du dossier impossible"})
				return
			}
			type pubFile struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				RelPath    string `json:"relPath"`
				Size       int64  `json:"size"`
				MimeType   string `json:"mimeType"`
				CanPreview bool   `json:"canPreview"`
			}
			outFiles := make([]pubFile, 0, len(files))
			var totalSize int64
			for _, f := range files {
				totalSize += f.Size
				outFiles = append(outFiles, pubFile{
					ID:         f.ID,
					Name:       f.Name,
					RelPath:    relByFile[f.ID],
					Size:       f.Size,
					MimeType:   f.MimeType,
					CanPreview: resolvePreviewMIME(f.Name, f.MimeType) != "",
				})
			}
			resp["files"] = outFiles
			resp["size"] = totalSize
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	writeJSON(w, http.StatusNotFound, map[string]string{"error": "lien de partage introuvable"})
}

func (s *Server) handlePublicShareUnlock(w http.ResponseWriter, r *http.Request) {
	sh, ok := s.resolveActiveShare(w, r)
	if !ok {
		return
	}
	if !sh.HasPassword || sh.PasswordHash == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"unlocked": true})
		return
	}
	ip := s.clientIP(r)
	key := "share:" + ip + ":" + sh.ID
	if !s.limiter.Reserve(key) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		s.limiter.Release(key)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if !auth.VerifyPassword(body.Password, *sh.PasswordHash) {
		uid := sh.UserID
		s.audit(r, &uid, "public", "share.unlock", sh.ID, false)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe incorrect"})
		return
	}
	s.limiter.Clear(key)
	uid := sh.UserID
	s.audit(r, &uid, "public", "share.unlock", sh.ID, true)

	http.SetCookie(w, &http.Cookie{
		Name:     shareCookieName(sh.ID),
		Value:    computeShareUnlockMAC(*sh.PasswordHash, sh.Token),
		Path:     "/api/v1/public/shares/" + sh.Token,
		MaxAge:   86400,
		HttpOnly: true,
		Secure:   s.isHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"unlocked": true})
}

func shouldCountShareDownload(rangeHeader string) bool {
	rng := strings.TrimSpace(rangeHeader)
	if rng == "" {
		return true
	}
	lower := strings.ToLower(rng)
	if !strings.HasPrefix(lower, "bytes=") {
		return true
	}
	spec := strings.TrimSpace(strings.TrimPrefix(lower, "bytes="))
	firstRange, _, _ := strings.Cut(spec, ",")
	start, _, hasDash := strings.Cut(strings.TrimSpace(firstRange), "-")
	return hasDash && strings.TrimSpace(start) == "0"
}

func (s *Server) handlePublicShareDownload(w http.ResponseWriter, r *http.Request) {
	sh, ok := s.resolveActiveShare(w, r)
	if !ok {
		return
	}
	if !isShareUnlocked(r, sh) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe requis"})
		return
	}

	shouldCount := shouldCountShareDownload(r.Header.Get("Range"))

	// Cas 1 : fichier unique partagé
	if sh.Kind == "file" && sh.FileID != nil {
		rec, err := s.repo.GetFile(r.Context(), sh.UserID, *sh.FileID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		s.serveSharedFileDownload(w, r, sh.ID, rec, shouldCount)
		return
	}

	// Cas 2 : dossier partagé (soit un fichier précis du sous-arbre via ?file_id=..., soit ZIP complet)
	if sh.Kind == "folder" && sh.FolderID != nil {
		if fid := strings.TrimSpace(r.URL.Query().Get("file_id")); fid != "" {
			if _, err := uuid.Parse(fid); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de fichier invalide"})
				return
			}
			rec, err := s.repo.GetFileInFolderSubtree(r.Context(), sh.UserID, *sh.FolderID, fid)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable dans ce partage"})
				return
			}
			s.serveSharedFileDownload(w, r, sh.ID, rec, shouldCount)
			return
		}

		folder, entries, err := s.repo.FolderArchiveEntries(r.Context(), sh.UserID, *sh.FolderID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
			return
		}
		if shouldCount {
			if err := s.repo.IncrementShareDownloads(r.Context(), sh.ID); err != nil {
				writeJSON(w, http.StatusGone, map[string]string{"error": "la limite de téléchargements de ce lien a été atteinte"})
				return
			}
			uid := sh.UserID
			s.audit(r, &uid, "public", "share.access", folder.Name+".zip", true)
		}
		cd := mime.FormatMediaType("attachment", map[string]string{"filename": folder.Name + ".zip"})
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
				_, _ = zw.CreateHeader(&zip.FileHeader{
					Name:     safePath + "/",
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
				Name:     safePath,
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
		return
	}

	writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
}

func (s *Server) serveSharedFileDownload(w http.ResponseWriter, r *http.Request, shareID string, rec db.FileRecord, count bool) {
	rc, info, err := s.store.Get(r.Context(), rec.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "contenu introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture impossible"})
		return
	}
	defer rc.Close()

	if count {
		if err := s.repo.IncrementShareDownloads(r.Context(), shareID); err != nil {
			writeJSON(w, http.StatusGone, map[string]string{"error": "la limite de téléchargements de ce lien a été atteinte"})
			return
		}
		uid := rec.UserID
		s.audit(r, &uid, "public", "share.access", rec.Name, true)
	}
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": rec.Name})
	if cd == "" {
		cd = "attachment"
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("ETag", `"`+rec.SHA256+`"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, rec.Name, info.ModTime, rc)
}

func (s *Server) handlePublicSharePreview(w http.ResponseWriter, r *http.Request) {
	sh, ok := s.resolveActiveShare(w, r)
	if !ok {
		return
	}
	if !isShareUnlocked(r, sh) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "mot de passe requis"})
		return
	}

	var rec db.FileRecord
	var err error
	if sh.Kind == "file" && sh.FileID != nil {
		rec, err = s.repo.GetFile(r.Context(), sh.UserID, *sh.FileID)
	} else if sh.Kind == "folder" && sh.FolderID != nil {
		fid := strings.TrimSpace(r.URL.Query().Get("file_id"))
		if _, parseErr := uuid.Parse(fid); parseErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant de fichier invalide"})
			return
		}
		rec, err = s.repo.GetFileInFolderSubtree(r.Context(), sh.UserID, *sh.FolderID, fid)
	} else {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "partage introuvable"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
		return
	}

	previewMIME := resolvePreviewMIME(rec.Name, rec.MimeType)
	if previewMIME == "" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "aperçu non disponible pour ce type de fichier"})
		return
	}
	rc, info, err := s.store.Get(r.Context(), rec.StorageKey)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "contenu introuvable"})
		return
	}
	defer rc.Close()

	cd := mime.FormatMediaType("inline", map[string]string{"filename": rec.Name})
	if cd == "" {
		cd = "inline"
	}
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'")
	w.Header().Set("Content-Type", previewMIME)
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("ETag", `"`+rec.SHA256+`"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, rec.Name, info.ModTime, rc)
}
