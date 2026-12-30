package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/webdavmount"
)

const settingWebDAVMountsEnabled = "webdav_mounts_enabled"

// isWebDAVMountsEnabled retourne true uniquement si l'admin a activé les montages WebDAV externes.
// Désactivé par défaut (coupe-circuit réseau sortant total, indépendant du serveur /dav/ entrant).
func (s *Server) isWebDAVMountsEnabled(ctx context.Context) bool {
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return false
	}
	return settings[settingWebDAVMountsEnabled] == "1"
}

type webdavMountSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ReadOnly   bool   `json:"readOnly"`
	Visibility string `json:"visibility"`
}

func canAccessWebDAVMount(u db.User, m db.WebDAVMount) bool {
	return canUserAccessMount(u, m.OwnerID, m.Visibility, m.TargetUserID)
}

func (s *Server) newWebDAVClient(m db.WebDAVMount) (*webdavmount.Client, error) {
	var password string
	if m.PasswordEnc != "" {
		if s.s3Secrets == nil {
			return nil, errors.New("coffre de chiffrement montages indisponible")
		}
		dec, err := s.s3Secrets.Decrypt("webdav:"+m.ID, m.PasswordEnc)
		if err != nil {
			return nil, err
		}
		password = dec
	}
	return webdavmount.New(webdavmount.Config{
		Endpoint:      m.Endpoint,
		BasePath:      m.BasePath,
		Username:      m.Username,
		Password:      password,
		SkipTLSVerify: m.SkipTLSVerify,
	})
}

func (s *Server) resolveAccessibleWebDAVMount(ctx context.Context, u db.User, id string, requireWrite bool) (db.WebDAVMount, *webdavmount.Client, int, string) {
	if !s.isWebDAVMountsEnabled(ctx) {
		return db.WebDAVMount{}, nil, http.StatusNotFound, "montages WebDAV externes désactivés"
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return db.WebDAVMount{}, nil, http.StatusBadRequest, "identifiant de montage WebDAV manquant"
	}
	m, err := s.repo.GetWebDAVMount(ctx, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return db.WebDAVMount{}, nil, http.StatusNotFound, "montage WebDAV introuvable"
		}
		return db.WebDAVMount{}, nil, http.StatusInternalServerError, "erreur interne"
	}
	if !m.Enabled || !canAccessWebDAVMount(u, m) {
		return db.WebDAVMount{}, nil, http.StatusNotFound, "montage WebDAV introuvable"
	}
	if requireWrite && m.ReadOnly {
		return db.WebDAVMount{}, nil, http.StatusForbidden, "ce montage WebDAV est en lecture seule"
	}
	cli, err := s.newWebDAVClient(m)
	if err != nil {
		return db.WebDAVMount{}, nil, http.StatusBadGateway, "configuration WebDAV invalide : " + err.Error()
	}
	return m, cli, 0, ""
}

/* ---------- Administration des montages WebDAV externes ---------- */

type webdavMountInput struct {
	MountID       string  `json:"mountId,omitempty"`
	Name          string  `json:"name"`
	Endpoint      string  `json:"endpoint"`
	BasePath      string  `json:"basePath"`
	Username      string  `json:"username"`
	Password      string  `json:"password"`
	ClearPassword bool    `json:"clearPassword"`
	SkipTLSVerify bool    `json:"skipTlsVerify"`
	ReadOnly      bool    `json:"readOnly"`
	Enabled       *bool   `json:"enabled"`
	Visibility    string  `json:"visibility"`
	TargetUserID  *string `json:"targetUserId"`
}

func (s *Server) handleAdminToggleWebDAVMountsGlobal(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	val := "0"
	state := "disabled"
	if req.Enabled {
		val = "1"
		state = "enabled"
	}
	if err := s.repo.SetAppSetting(r.Context(), settingWebDAVMountsEnabled, val); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.webdav_mount.toggle", state, true)
	writeJSON(w, http.StatusOK, map[string]bool{"webdavMountsEnabled": req.Enabled})
}

func (s *Server) handleAdminListWebDAVMounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.repo.ListAllWebDAVMounts(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des montages WebDAV impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"webdavMountsEnabled": s.isWebDAVMountsEnabled(r.Context()),
		"mounts":              list,
	})
}

func (s *Server) handleAdminTestWebDAVMount(w http.ResponseWriter, r *http.Request) {
	if !s.isWebDAVMountsEnabled(r.Context()) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "activez d'abord les montages WebDAV externes"})
		return
	}
	var in webdavMountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	password := in.Password
	if strings.TrimSpace(in.MountID) != "" && password == "" && !in.ClearPassword {
		existing, err := s.repo.GetWebDAVMount(r.Context(), strings.TrimSpace(in.MountID))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage WebDAV introuvable"})
			return
		}
		if existing.PasswordEnc != "" {
			dec, err := s.s3Secrets.Decrypt("webdav:"+existing.ID, existing.PasswordEnc)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture mot de passe enregistré impossible"})
				return
			}
			password = dec
		}
	}

	cli, err := webdavmount.New(webdavmount.Config{
		Endpoint:      in.Endpoint,
		BasePath:      in.BasePath,
		Username:      in.Username,
		Password:      password,
		SkipTLSVerify: in.SkipTLSVerify,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	testCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := cli.Test(testCtx); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminCreateWebDAVMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in webdavMountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := validateName(in.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom du montage invalide : " + err.Error()})
		return
	}
	validCfg, err := webdavmount.ValidateConfig(webdavmount.Config{
		Endpoint:      in.Endpoint,
		BasePath:      in.BasePath,
		Username:      in.Username,
		Password:      in.Password,
		SkipTLSVerify: in.SkipTLSVerify,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	vis, targetUID, err := s.validateMountVisibility(r.Context(), in.Visibility, in.TargetUserID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	id := uuid.NewString()
	var encPass string
	if validCfg.Password != "" {
		encPass, err = s.s3Secrets.Encrypt("webdav:"+id, validCfg.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement mot de passe WebDAV impossible"})
			return
		}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	m := db.WebDAVMount{
		ID:            id,
		OwnerID:       u.ID,
		Name:          name,
		Endpoint:      validCfg.Endpoint,
		BasePath:      validCfg.BasePath,
		Username:      validCfg.Username,
		PasswordEnc:   encPass,
		HasPassword:   encPass != "",
		SkipTLSVerify: validCfg.SkipTLSVerify,
		ReadOnly:      in.ReadOnly,
		Enabled:       enabled,
		Visibility:    vis,
		TargetUserID:  targetUID,
		CreatedAt:     time.Now().Unix(),
	}
	if err := s.repo.CreateWebDAVMount(r.Context(), m); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création du montage WebDAV impossible"})
		return
	}
	created, err := s.repo.GetWebDAVMount(r.Context(), id)
	if err != nil {
		created = m
	}
	s.audit(r, &u.ID, u.Username, "admin.webdav_mount.create", fmt.Sprintf("%s (%s)", name, validCfg.Endpoint), true)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleAdminUpdateWebDAVMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	existing, err := s.repo.GetWebDAVMount(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage WebDAV introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	var in webdavMountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := validateName(in.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom du montage invalide : " + err.Error()})
		return
	}
	validCfg, err := webdavmount.ValidateConfig(webdavmount.Config{
		Endpoint:      in.Endpoint,
		BasePath:      in.BasePath,
		Username:      in.Username,
		Password:      in.Password,
		SkipTLSVerify: in.SkipTLSVerify,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	vis, targetUID, err := s.validateMountVisibility(r.Context(), in.Visibility, in.TargetUserID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	encPass := existing.PasswordEnc
	if in.ClearPassword {
		encPass = ""
	} else if validCfg.Password != "" {
		encPass, err = s.s3Secrets.Encrypt("webdav:"+existing.ID, validCfg.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement mot de passe WebDAV impossible"})
			return
		}
	}

	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	existing.Name = name
	existing.Endpoint = validCfg.Endpoint
	existing.BasePath = validCfg.BasePath
	existing.Username = validCfg.Username
	existing.PasswordEnc = encPass
	existing.SkipTLSVerify = validCfg.SkipTLSVerify
	existing.ReadOnly = in.ReadOnly
	existing.Enabled = enabled
	existing.Visibility = vis
	existing.TargetUserID = targetUID

	updated, err := s.repo.UpdateWebDAVMount(r.Context(), existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour du montage WebDAV impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.webdav_mount.update", fmt.Sprintf("%s (%s)", updated.Name, updated.Endpoint), true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminToggleWebDAVMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	existing, err := s.repo.GetWebDAVMount(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage WebDAV introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	existing.Enabled = req.Enabled
	updated, err := s.repo.UpdateWebDAVMount(r.Context(), existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	state := "paused"
	if req.Enabled {
		state = "resumed"
	}
	s.audit(r, &u.ID, u.Username, "admin.webdav_mount.update", fmt.Sprintf("%s (%s)", updated.Name, state), true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteWebDAVMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	existing, err := s.repo.GetWebDAVMount(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage WebDAV introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}
	if err := s.repo.DeleteWebDAVMount(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.webdav_mount.delete", existing.Name, true)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

/* ---------- Parcours & opérations utilisateur WebDAV externe ---------- */

func (s *Server) handleListAccessibleWebDAVMounts(w http.ResponseWriter, r *http.Request) {
	if !s.isWebDAVMountsEnabled(r.Context()) {
		writeJSON(w, http.StatusOK, map[string]any{"mounts": []webdavMountSummary{}})
		return
	}
	u := currentUser(r)
	list, err := s.repo.ListAccessibleWebDAVMounts(r.Context(), u.ID, u.Role == "admin")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des montages WebDAV impossible"})
		return
	}
	out := make([]webdavMountSummary, 0, len(list))
	for _, m := range list {
		out = append(out, webdavMountSummary{
			ID:         m.ID,
			Name:       m.Name,
			ReadOnly:   m.ReadOnly,
			Visibility: m.Visibility,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"mounts": out})
}

func (s *Server) handleWebDAVMountList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	m, cli, status, msg := s.resolveAccessibleWebDAVMount(r.Context(), u, r.PathValue("id"), false)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	relPath := r.URL.Query().Get("path")
	res, err := cli.List(r.Context(), relPath)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mount": webdavMountSummary{
			ID:         m.ID,
			Name:       m.Name,
			ReadOnly:   m.ReadOnly,
			Visibility: m.Visibility,
		},
		"path":    res.Path,
		"entries": res.Entries,
	})
}

func (s *Server) handleWebDAVMountCreateFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, status, msg := s.resolveAccessibleWebDAVMount(r.Context(), u, r.PathValue("id"), true)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	created, err := cli.Mkdir(r.Context(), req.Path, req.Name)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": created})
}

func (s *Server) handleWebDAVMountRename(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, status, msg := s.resolveAccessibleWebDAVMount(r.Context(), u, r.PathValue("id"), true)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	var req struct {
		Path    string `json:"path"`
		NewName string `json:"newName"`
		IsDir   bool   `json:"isDir"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	newPath, err := cli.Rename(r.Context(), req.Path, req.NewName, req.IsDir)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": newPath})
}

func (s *Server) handleWebDAVMountDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, status, msg := s.resolveAccessibleWebDAVMount(r.Context(), u, r.PathValue("id"), true)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	relPath := r.URL.Query().Get("path")
	isDir := r.URL.Query().Get("isDir") == "1" || r.URL.Query().Get("isDir") == "true"
	if err := cli.Delete(r.Context(), relPath, isDir); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleWebDAVMountUpload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, status, msg := s.resolveAccessibleWebDAVMount(r.Context(), u, r.PathValue("id"), true)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}

	relDir, err := webdavmount.CleanRelPath(r.URL.Query().Get("path"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	maxUp := s.maxUploadBytes(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, maxUp+4<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête multipart attendue"})
		return
	}

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "lecture de l'envoi impossible"})
			return
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}
		fname, err := webdavmount.ValidateEntryName(filepath.Base(part.FileName()))
		if err != nil {
			part.Close()
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom de fichier invalide"})
			return
		}
		targetRel := fname
		if relDir != "" {
			targetRel = relDir + "/" + fname
		}
		ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(fname)))
		if ct == "" {
			ct = "application/octet-stream"
		}
		limited := &io.LimitedReader{R: part, N: maxUp + 1}
		err = cli.Put(r.Context(), targetRel, limited, -1, ct)
		part.Close()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		if limited.N == 0 {
			_ = cli.Delete(r.Context(), targetRel, false)
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier trop volumineux"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"path": targetRel})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "aucun fichier fourni"})
}

func (s *Server) handleWebDAVMountPutText(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, status, msg := s.resolveAccessibleWebDAVMount(r.Context(), u, r.PathValue("id"), true)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxEditableTextBytes+64<<10)
	var req struct {
		Dir     string `json:"dir"`
		Name    string `json:"name"`
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := readLargeTextJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(req.Content) > maxEditableTextBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier texte trop volumineux (max 2 Mo)"})
		return
	}
	if !utf8.ValidString(req.Content) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "encodage UTF-8 requis"})
		return
	}

	var targetRel string
	if strings.TrimSpace(req.Path) != "" {
		clean, err := webdavmount.CleanRelPath(req.Path)
		if err != nil || clean == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chemin cible invalide"})
			return
		}
		targetRel = clean
	} else {
		dir, err := webdavmount.CleanRelPath(req.Dir)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		name, err := webdavmount.ValidateEntryName(req.Name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom de fichier invalide"})
			return
		}
		if filepath.Ext(name) == "" {
			name += ".md"
		}
		targetRel = name
		if dir != "" {
			targetRel = dir + "/" + name
		}
	}

	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(targetRel)))
	if ct == "" {
		ct = "text/plain; charset=utf-8"
	}
	data := []byte(req.Content)
	if err := cli.Put(r.Context(), targetRel, bytes.NewReader(data), int64(len(data)), ct); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": targetRel, "size": len(data)})
}

func (s *Server) handleWebDAVMountDownload(w http.ResponseWriter, r *http.Request) {
	s.serveWebDAVMountFile(w, r, false)
}

func (s *Server) handleWebDAVMountPreview(w http.ResponseWriter, r *http.Request) {
	s.serveWebDAVMountFile(w, r, true)
}

func (s *Server) serveWebDAVMountFile(w http.ResponseWriter, r *http.Request, inline bool) {
	u := currentUser(r)
	_, cli, status, msg := s.resolveAccessibleWebDAVMount(r.Context(), u, r.PathValue("id"), false)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	relPath, err := webdavmount.CleanRelPath(r.URL.Query().Get("path"))
	if err != nil || relPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chemin de fichier invalide"})
		return
	}

	rangeHdr := ""
	if inline {
		rangeHdr = r.Header.Get("Range")
	}
	resp, err := cli.Get(r.Context(), relPath, rangeHdr)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	defer resp.Body.Close()

	baseName := path.Base(relPath)
	ext := strings.ToLower(filepath.Ext(baseName))
	ct := resp.Header.Get("Content-Type")
	if ct == "" || strings.HasPrefix(ct, "application/octet-stream") {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			ct = byExt
		} else {
			ct = "application/octet-stream"
		}
	}

	if inline {
		// Bloque tout rendu actif HTML/SVG/XHTML en aperçu inline (anti-XSS).
		lowerCT := strings.ToLower(ct)
		if ext == ".html" || ext == ".htm" || ext == ".xhtml" || ext == ".svg" || ext == ".svgz" ||
			strings.Contains(lowerCT, "html") || strings.Contains(lowerCT, "svg") {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "aperçu direct désactivé pour ce type de fichier (téléchargez-le)"})
			return
		}
	}

	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
	if inline {
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'none'; script-src 'none'; sandbox")
		h.Set("Content-Type", ct)
		h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": baseName}))
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": baseName}))
	}

	if ar := resp.Header.Get("Accept-Ranges"); ar != "" {
		h.Set("Accept-Ranges", ar)
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		h.Set("Content-Range", cr)
	}
	if resp.ContentLength >= 0 {
		h.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}

	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
