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
	"cloud/internal/sftpmount"
)

const settingSFTPEnabled = "sftp_enabled"

// isSFTPEnabled retourne true uniquement si l'administrateur a activé les stockages SFTP.
// Désactivé par défaut (coupe-circuit réseau sortant total).
func (s *Server) isSFTPEnabled(ctx context.Context) bool {
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return false
	}
	return settings[settingSFTPEnabled] == "1"
}

type sftpMountSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ReadOnly   bool   `json:"readOnly"`
	Visibility string `json:"visibility"`
}

func canAccessSFTPMount(u db.User, m db.SFTPMount) bool {
	if u.Role == "admin" && m.OwnerID == u.ID {
		return true
	}
	switch m.Visibility {
	case "all":
		return true
	case "user":
		return m.TargetUserID != nil && *m.TargetUserID == u.ID
	case "private":
		return m.OwnerID == u.ID
	default:
		return false
	}
}

func (s *Server) dialSFTPMount(ctx context.Context, m db.SFTPMount) (*sftpmount.Client, error) {
	if s.s3Secrets == nil {
		return nil, errors.New("coffre de chiffrement montages indisponible")
	}
	secret, err := s.s3Secrets.Decrypt("sftp:"+m.ID, m.SecretEnc)
	if err != nil {
		return nil, err
	}
	var pass string
	if m.PassphraseEnc != "" {
		pass, err = s.s3Secrets.Decrypt("sftp-pass:"+m.ID, m.PassphraseEnc)
		if err != nil {
			return nil, err
		}
	}
	return sftpmount.Dial(ctx, sftpmount.Config{
		Host:            m.Host,
		Port:            m.Port,
		Username:        m.Username,
		BasePath:        m.BasePath,
		AuthType:        m.AuthType,
		Secret:          secret,
		Passphrase:      pass,
		HostFingerprint: m.HostFingerprint,
	})
}

func (s *Server) resolveAccessibleSFTPMount(ctx context.Context, u db.User, id string, requireWrite bool) (db.SFTPMount, *sftpmount.Client, int, string) {
	if !s.isSFTPEnabled(ctx) {
		return db.SFTPMount{}, nil, http.StatusNotFound, "stockages SFTP désactivés"
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return db.SFTPMount{}, nil, http.StatusBadRequest, "identifiant de montage SFTP manquant"
	}
	m, err := s.repo.GetSFTPMount(ctx, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return db.SFTPMount{}, nil, http.StatusNotFound, "montage SFTP introuvable"
		}
		return db.SFTPMount{}, nil, http.StatusInternalServerError, "erreur interne"
	}
	if !m.Enabled || !canAccessSFTPMount(u, m) {
		return db.SFTPMount{}, nil, http.StatusNotFound, "montage SFTP introuvable"
	}
	if requireWrite && m.ReadOnly {
		return db.SFTPMount{}, nil, http.StatusForbidden, "ce montage SFTP est en lecture seule"
	}
	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cli, err := s.dialSFTPMount(dialCtx, m)
	if err != nil {
		if errors.Is(err, sftpmount.ErrHostKeyMismatch) {
			return db.SFTPMount{}, nil, http.StatusBadGateway, err.Error()
		}
		return db.SFTPMount{}, nil, http.StatusBadGateway, "connexion SFTP impossible : " + err.Error()
	}
	return m, cli, 0, ""
}

/* ---------- Administration SFTP ---------- */

type sftpMountInput struct {
	MountID         string  `json:"mountId,omitempty"`
	Name            string  `json:"name"`
	Host            string  `json:"host"`
	Port            int     `json:"port"`
	Username        string  `json:"username"`
	BasePath        string  `json:"basePath"`
	AuthType        string  `json:"authType"`
	Secret          string  `json:"secret"`
	Passphrase      string  `json:"passphrase"`
	ClearPassphrase bool    `json:"clearPassphrase"`
	HostFingerprint string  `json:"hostFingerprint"`
	ReadOnly        bool    `json:"readOnly"`
	Enabled         *bool   `json:"enabled"`
	Visibility      string  `json:"visibility"`
	TargetUserID    *string `json:"targetUserId"`
}

func (s *Server) handleAdminToggleSFTPGlobal(w http.ResponseWriter, r *http.Request) {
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
	if err := s.repo.SetAppSetting(r.Context(), settingSFTPEnabled, val); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.sftp.toggle", state, true)
	writeJSON(w, http.StatusOK, map[string]bool{"sftpEnabled": req.Enabled})
}

func (s *Server) handleAdminListSFTPMounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.repo.ListAllSFTPMounts(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des montages SFTP impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sftpEnabled": s.isSFTPEnabled(r.Context()),
		"mounts":      list,
	})
}

func (s *Server) handleAdminProbeSFTP(w http.ResponseWriter, r *http.Request) {
	if !s.isSFTPEnabled(r.Context()) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "activez d'abord les stockages SFTP"})
		return
	}
	var req struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	probeCtx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	res, err := sftpmount.ProbeHostKey(probeCtx, req.Host, req.Port)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAdminTestSFTPMount(w http.ResponseWriter, r *http.Request) {
	if !s.isSFTPEnabled(r.Context()) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "activez d'abord les stockages SFTP"})
		return
	}
	var in sftpMountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	secret := in.Secret
	pass := in.Passphrase
	if strings.TrimSpace(in.MountID) != "" {
		existing, err := s.repo.GetSFTPMount(r.Context(), strings.TrimSpace(in.MountID))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage SFTP introuvable"})
			return
		}
		if secret == "" {
			dec, err := s.s3Secrets.Decrypt("sftp:"+existing.ID, existing.SecretEnc)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture secret enregistré impossible"})
				return
			}
			secret = dec
		}
		if pass == "" && !in.ClearPassphrase && existing.PassphraseEnc != "" {
			if dec, err := s.s3Secrets.Decrypt("sftp-pass:"+existing.ID, existing.PassphraseEnc); err == nil {
				pass = dec
			}
		}
	}

	testCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	cli, err := sftpmount.Dial(testCtx, sftpmount.Config{
		Host:            in.Host,
		Port:            in.Port,
		Username:        in.Username,
		BasePath:        in.BasePath,
		AuthType:        in.AuthType,
		Secret:          secret,
		Passphrase:      pass,
		HostFingerprint: in.HostFingerprint,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "connexion SFTP échouée : " + err.Error()})
		return
	}
	defer cli.Close()

	if _, err := cli.List(""); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "lecture du dossier racine SFTP échouée : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminCreateSFTPMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in sftpMountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := validateName(in.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom du montage invalide : " + err.Error()})
		return
	}
	validCfg, err := sftpmount.ValidateConfig(sftpmount.Config{
		Host:            in.Host,
		Port:            in.Port,
		Username:        in.Username,
		BasePath:        in.BasePath,
		AuthType:        in.AuthType,
		Secret:          in.Secret,
		Passphrase:      in.Passphrase,
		HostFingerprint: in.HostFingerprint,
	}, true)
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
	encSecret, err := s.s3Secrets.Encrypt("sftp:"+id, validCfg.Secret)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement secret SSH impossible"})
		return
	}
	var encPass string
	if validCfg.Passphrase != "" {
		encPass, err = s.s3Secrets.Encrypt("sftp-pass:"+id, validCfg.Passphrase)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement passphrase SSH impossible"})
			return
		}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	m := db.SFTPMount{
		ID:              id,
		OwnerID:         u.ID,
		Name:            name,
		Host:            validCfg.Host,
		Port:            validCfg.Port,
		Username:        validCfg.Username,
		BasePath:        validCfg.BasePath,
		AuthType:        validCfg.AuthType,
		SecretEnc:       encSecret,
		PassphraseEnc:   encPass,
		HostFingerprint: validCfg.HostFingerprint,
		ReadOnly:        in.ReadOnly,
		Enabled:         enabled,
		Visibility:      vis,
		TargetUserID:    targetUID,
		CreatedAt:       time.Now().Unix(),
	}
	if err := s.repo.CreateSFTPMount(r.Context(), m); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement du montage SFTP impossible"})
		return
	}
	saved, err := s.repo.GetSFTPMount(r.Context(), id)
	if err != nil {
		saved = m
	}
	s.audit(r, &u.ID, u.Username, "admin.sftp.create", name+" ("+validCfg.Host+")", true)
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleAdminUpdateSFTPMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	existing, err := s.repo.GetSFTPMount(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage SFTP introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	var in sftpMountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := validateName(in.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom du montage invalide : " + err.Error()})
		return
	}

	plainSecret := in.Secret
	keepSecret := plainSecret == ""
	if keepSecret {
		dec, err := s.s3Secrets.Decrypt("sftp:"+existing.ID, existing.SecretEnc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "déchiffrement secret existant impossible"})
			return
		}
		plainSecret = dec
	}

	validCfg, err := sftpmount.ValidateConfig(sftpmount.Config{
		Host:            in.Host,
		Port:            in.Port,
		Username:        in.Username,
		BasePath:        in.BasePath,
		AuthType:        in.AuthType,
		Secret:          plainSecret,
		Passphrase:      in.Passphrase,
		HostFingerprint: in.HostFingerprint,
	}, true)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	vis, targetUID, err := s.validateMountVisibility(r.Context(), in.Visibility, in.TargetUserID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	encSecret := existing.SecretEnc
	if !keepSecret {
		enc, err := s.s3Secrets.Encrypt("sftp:"+existing.ID, validCfg.Secret)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement secret SSH impossible"})
			return
		}
		encSecret = enc
	}

	encPass := existing.PassphraseEnc
	if in.ClearPassphrase {
		encPass = ""
	} else if in.Passphrase != "" {
		enc, err := s.s3Secrets.Encrypt("sftp-pass:"+existing.ID, in.Passphrase)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement passphrase SSH impossible"})
			return
		}
		encPass = enc
	}

	existing.Name = name
	existing.Host = validCfg.Host
	existing.Port = validCfg.Port
	existing.Username = validCfg.Username
	existing.BasePath = validCfg.BasePath
	existing.AuthType = validCfg.AuthType
	existing.SecretEnc = encSecret
	existing.PassphraseEnc = encPass
	existing.HostFingerprint = validCfg.HostFingerprint
	existing.ReadOnly = in.ReadOnly
	if in.Enabled != nil {
		existing.Enabled = *in.Enabled
	}
	existing.Visibility = vis
	existing.TargetUserID = targetUID

	updated, err := s.repo.UpdateSFTPMount(r.Context(), existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour montage SFTP impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.sftp.update", name, true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminToggleSFTPMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	existing, err := s.repo.GetSFTPMount(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage SFTP introuvable"})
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
	updated, err := s.repo.UpdateSFTPMount(r.Context(), existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	state := "paused"
	if req.Enabled {
		state = "active"
	}
	s.audit(r, &u.ID, u.Username, "admin.sftp.update", existing.Name+" ("+state+")", true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteSFTPMount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.repo.DeleteSFTPMount(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage SFTP introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.sftp.delete", id, true)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

/* ---------- Accès utilisateur aux montages SFTP ---------- */

func (s *Server) handleListAccessibleSFTPMounts(w http.ResponseWriter, r *http.Request) {
	if !s.isSFTPEnabled(r.Context()) {
		writeJSON(w, http.StatusOK, map[string]any{"mounts": []sftpMountSummary{}})
		return
	}
	u := currentUser(r)
	list, err := s.repo.ListAccessibleSFTPMounts(r.Context(), u.ID, u.Role == "admin")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des montages SFTP impossible"})
		return
	}
	out := make([]sftpMountSummary, 0, len(list))
	for _, m := range list {
		out = append(out, sftpMountSummary{
			ID:         m.ID,
			Name:       m.Name,
			ReadOnly:   m.ReadOnly,
			Visibility: m.Visibility,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"mounts": out})
}

func (s *Server) handleSFTPList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	m, cli, code, msg := s.resolveAccessibleSFTPMount(r.Context(), u, r.PathValue("id"), false)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	defer cli.Close()

	relPath, err := sftpmount.CleanRelPath(r.URL.Query().Get("path"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	entries, err := cli.List(relPath)
	if err != nil {
		if errors.Is(err, sftpmount.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, sftpmount.ErrPathEscape) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "lecture SFTP impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mount": sftpMountSummary{
			ID:         m.ID,
			Name:       m.Name,
			ReadOnly:   m.ReadOnly,
			Visibility: m.Visibility,
		},
		"path":    relPath,
		"entries": entries,
	})
}

func (s *Server) handleSFTPUpload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleSFTPMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	defer cli.Close()

	dirPath, err := sftpmount.CleanRelPath(r.URL.Query().Get("path"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	maxUp := s.maxUploadBytes(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, maxUp+10<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "flux multipart requis"})
		return
	}
	var uploadedPath string
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "lecture multipart échouée"})
			return
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		name, err := validateName(filepath.Base(part.FileName()))
		if err != nil {
			_ = part.Close()
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		target := name
		if dirPath != "" {
			target = dirPath + "/" + name
		}
		if _, err := cli.PutStream(target, part, maxUp); err != nil {
			_ = part.Close()
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "envoi SFTP échoué : " + err.Error()})
			return
		}
		_ = part.Close()
		uploadedPath = target
		break
	}
	if uploadedPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "champ fichier manquant"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": uploadedPath})
}

func (s *Server) handleSFTPCreateFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleSFTPMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	defer cli.Close()

	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := validateName(req.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	created, err := cli.Mkdir(req.Path, name)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "création du dossier SFTP impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": created})
}

func (s *Server) handleSFTPDownload(w http.ResponseWriter, r *http.Request) {
	s.serveSFTPFile(w, r, false)
}

func (s *Server) handleSFTPPreview(w http.ResponseWriter, r *http.Request) {
	s.serveSFTPFile(w, r, true)
}

func parseByteRange(hdr string, totalSize int64) (start, length int64, partial bool, err error) {
	if hdr == "" || totalSize <= 0 {
		return 0, totalSize, false, nil
	}
	if !strings.HasPrefix(hdr, "bytes=") {
		return 0, totalSize, false, nil
	}
	spec := strings.Split(strings.TrimPrefix(hdr, "bytes="), ",")[0]
	parts := strings.SplitN(strings.TrimSpace(spec), "-", 2)
	if len(parts) != 2 {
		return 0, 0, false, errors.New("plage invalide")
	}
	if parts[0] == "" {
		suffix, e := strconv.ParseInt(parts[1], 10, 64)
		if e != nil || suffix <= 0 {
			return 0, 0, false, errors.New("plage invalide")
		}
		if suffix > totalSize {
			suffix = totalSize
		}
		return totalSize - suffix, suffix, true, nil
	}
	st, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil || st < 0 || st >= totalSize {
		return 0, 0, false, errors.New("plage hors limites")
	}
	end := totalSize - 1
	if parts[1] != "" {
		en, e := strconv.ParseInt(parts[1], 10, 64)
		if e != nil || en < st {
			return 0, 0, false, errors.New("plage invalide")
		}
		if en >= totalSize {
			en = totalSize - 1
		}
		end = en
	}
	return st, end - st + 1, true, nil
}

func (s *Server) serveSFTPFile(w http.ResponseWriter, r *http.Request, inline bool) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleSFTPMount(r.Context(), u, r.PathValue("id"), false)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	defer cli.Close()

	cleanPath, err := sftpmount.CleanRelPath(r.URL.Query().Get("path"))
	if err != nil || cleanPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chemin SFTP invalide"})
		return
	}
	fileName := path.Base(cleanPath)

	attrs, err := cli.Stat(cleanPath)
	if err != nil {
		if errors.Is(err, sftpmount.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, sftpmount.ErrPathEscape) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "lecture SFTP impossible : " + err.Error()})
		return
	}
	if attrs.IsDir {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cet élément est un dossier"})
		return
	}

	rawCT := mime.TypeByExtension(strings.ToLower(filepath.Ext(fileName)))
	if rawCT == "" {
		rawCT = "application/octet-stream"
	}

	if inline {
		previewMIME := resolvePreviewMIME(fileName, rawCT)
		if previewMIME == "" {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "aperçu non disponible pour ce type de fichier"})
			return
		}
		cd := mime.FormatMediaType("inline", map[string]string{"filename": fileName})
		if cd == "" {
			cd = "inline"
		}
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'")
		w.Header().Set("Content-Type", previewMIME)
		w.Header().Set("Content-Disposition", cd)
	} else {
		cd := mime.FormatMediaType("attachment", map[string]string{"filename": fileName})
		if cd == "" {
			cd = "attachment"
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", cd)
	}

	start, length, partial, rErr := parseByteRange(r.Header.Get("Range"), attrs.Size)
	if rErr != nil {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", attrs.Size))
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}

	rc, _, err := cli.OpenRead(cleanPath, start, length)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "ouverture SFTP impossible : " + err.Error()})
		return
	}
	defer rc.Close()

	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	if attrs.ModTime > 0 {
		w.Header().Set("Last-Modified", time.Unix(attrs.ModTime, 0).UTC().Format(http.TimeFormat))
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	if partial {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, start+length-1, attrs.Size))
		w.WriteHeader(http.StatusPartialContent)
	} else {
		w.WriteHeader(http.StatusOK)
	}
	_, _ = io.Copy(w, rc)
}

func (s *Server) handleSFTPRename(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleSFTPMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	defer cli.Close()

	var req struct {
		Path    string `json:"path"`
		NewName string `json:"newName"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	newName, err := validateName(req.NewName)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	dst, err := cli.Rename(req.Path, newName)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "renommage SFTP impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": dst})
}

func (s *Server) handleSFTPPutText(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleSFTPMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	defer cli.Close()

	var req struct {
		Dir     string `json:"dir"`
		Name    string `json:"name"`
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := readLargeTextJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide ou contenu trop volumineux (2 Mo max)"})
		return
	}
	if len(req.Content) > maxEditableTextBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier texte limité à 2 Mo"})
		return
	}
	if !utf8.ValidString(req.Content) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "contenu UTF-8 invalide"})
		return
	}

	var targetPath string
	if strings.TrimSpace(req.Path) != "" {
		cp, err := sftpmount.CleanRelPath(req.Path)
		if err != nil || cp == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chemin SFTP invalide"})
			return
		}
		targetPath = cp
	} else {
		name, err := validateName(req.Name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if !strings.Contains(name, ".") {
			name += ".md"
		}
		dirClean, err := sftpmount.CleanRelPath(req.Dir)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		targetPath = name
		if dirClean != "" {
			targetPath = dirClean + "/" + name
		}
	}

	data := []byte(req.Content)
	if _, err := cli.PutStream(targetPath, bytes.NewReader(data), maxEditableTextBytes); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "enregistrement SFTP impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": targetPath, "size": len(data)})
}

func (s *Server) handleSFTPDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleSFTPMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	defer cli.Close()

	isDir := r.URL.Query().Get("isDir") == "1"
	p := r.URL.Query().Get("path")
	if isDir {
		if err := cli.RemoveDirRecursive(p); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "suppression du dossier SFTP impossible : " + err.Error()})
			return
		}
	} else {
		if err := cli.RemoveFile(p); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "suppression SFTP impossible : " + err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
