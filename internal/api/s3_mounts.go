package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/s3mount"
)

const settingS3Enabled = "s3_enabled"

// isS3Enabled retourne true uniquement si l'administrateur a activé les stockages externes S3.
// Désactivé par défaut sur une nouvelle installation (coupe-circuit réseau sortant).
func (s *Server) isS3Enabled(ctx context.Context) bool {
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return false
	}
	return settings[settingS3Enabled] == "1"
}

type s3MountSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ReadOnly   bool   `json:"readOnly"`
	Visibility string `json:"visibility"`
}

func canAccessS3Mount(u db.User, m db.S3Mount) bool {
	return canUserAccessMount(u, m.OwnerID, m.Visibility, m.TargetUserID)
}

func (s *Server) buildS3Client(m db.S3Mount) (*s3mount.Client, error) {
	if s.s3Secrets == nil {
		return nil, errors.New("coffre de chiffrement S3 non initialisé")
	}
	secret, err := s.s3Secrets.Decrypt(m.ID, m.SecretKeyEnc)
	if err != nil {
		return nil, err
	}
	return s3mount.NewClient(s3mount.Config{
		Endpoint:      m.Endpoint,
		Bucket:        m.Bucket,
		Region:        m.Region,
		Prefix:        m.Prefix,
		AccessKey:     m.AccessKey,
		SecretKey:     secret,
		PathStyle:     m.PathStyle,
		SkipTLSVerify: m.SkipTLSVerify,
	})
}

func (s *Server) resolveAccessibleMount(ctx context.Context, u db.User, id string, requireWrite bool) (db.S3Mount, *s3mount.Client, int, string) {
	if !s.isS3Enabled(ctx) {
		return db.S3Mount{}, nil, http.StatusNotFound, "stockages externes S3 désactivés"
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return db.S3Mount{}, nil, http.StatusBadRequest, "identifiant de montage manquant"
	}
	m, err := s.repo.GetS3Mount(ctx, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return db.S3Mount{}, nil, http.StatusNotFound, "montage S3 introuvable"
		}
		return db.S3Mount{}, nil, http.StatusInternalServerError, "erreur interne"
	}
	if !m.Enabled || !canAccessS3Mount(u, m) {
		return db.S3Mount{}, nil, http.StatusNotFound, "montage S3 introuvable"
	}
	if requireWrite && m.ReadOnly {
		return db.S3Mount{}, nil, http.StatusForbidden, "ce montage S3 est en lecture seule"
	}
	cli, err := s.buildS3Client(m)
	if err != nil {
		return db.S3Mount{}, nil, http.StatusInternalServerError, "initialisation client S3 impossible"
	}
	return m, cli, 0, ""
}

/* ---------- Administration des montages S3 ---------- */

type s3MountInput struct {
	MountID       string  `json:"mountId,omitempty"` // utilisé uniquement pour /test sur un montage existant
	Name          string  `json:"name"`
	Endpoint      string  `json:"endpoint"`
	Bucket        string  `json:"bucket"`
	Region        string  `json:"region"`
	Prefix        string  `json:"prefix"`
	AccessKey     string  `json:"accessKey"`
	SecretKey     string  `json:"secretKey"`
	PathStyle     *bool   `json:"pathStyle"`
	SkipTLSVerify bool    `json:"skipTlsVerify"`
	ReadOnly      bool    `json:"readOnly"`
	Enabled       *bool   `json:"enabled"`
	Visibility    string  `json:"visibility"`
	TargetUserID  *string `json:"targetUserId"`
}

func (s *Server) validateMountVisibility(ctx context.Context, vis string, target *string) (string, *string, error) {
	v := strings.ToLower(strings.TrimSpace(vis))
	if v == "" {
		v = "private"
	}
	switch v {
	case "private", "all":
		return v, nil, nil
	case "user":
		if target == nil || strings.TrimSpace(*target) == "" {
			return "", nil, errors.New("choisissez l'utilisateur autorisé pour ce montage")
		}
		tid := strings.TrimSpace(*target)
		if _, err := s.repo.GetUserByID(ctx, tid); err != nil {
			return "", nil, errors.New("utilisateur ciblé introuvable")
		}
		return "user", &tid, nil
	default:
		return "", nil, errors.New("visibilité invalide (private, all ou user)")
	}
}

func (s *Server) handleAdminListS3Mounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.repo.ListAllS3Mounts(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des montages S3 impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"s3Enabled": s.isS3Enabled(r.Context()),
		"mounts":    list,
	})
}

func (s *Server) handleAdminToggleS3Global(w http.ResponseWriter, r *http.Request) {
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
	if err := s.repo.SetAppSetting(r.Context(), settingS3Enabled, val); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.s3.toggle", state, true)
	writeJSON(w, http.StatusOK, map[string]bool{"s3Enabled": req.Enabled})
}

func (s *Server) handleAdminToggleS3Mount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	existing, err := s.repo.GetS3Mount(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage S3 introuvable"})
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
	updated, err := s.repo.UpdateS3Mount(r.Context(), existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	state := "paused"
	if req.Enabled {
		state = "active"
	}
	s.audit(r, &u.ID, u.Username, "admin.s3.update", existing.Name+" ("+state+")", true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminTestS3Mount(w http.ResponseWriter, r *http.Request) {
	if !s.isS3Enabled(r.Context()) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "activez d'abord les stockages externes S3"})
		return
	}
	var in s3MountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	secret := in.SecretKey
	if secret == "" && strings.TrimSpace(in.MountID) != "" {
		existing, err := s.repo.GetS3Mount(r.Context(), strings.TrimSpace(in.MountID))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage S3 introuvable"})
			return
		}
		dec, err := s.s3Secrets.Decrypt(existing.ID, existing.SecretKeyEnc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de la clé enregistrée impossible"})
			return
		}
		secret = dec
	}

	pathStyle := true
	if in.PathStyle != nil {
		pathStyle = *in.PathStyle
	}
	cli, err := s3mount.NewClient(s3mount.Config{
		Endpoint:      in.Endpoint,
		Bucket:        in.Bucket,
		Region:        in.Region,
		Prefix:        in.Prefix,
		AccessKey:     in.AccessKey,
		SecretKey:     secret,
		PathStyle:     pathStyle,
		SkipTLSVerify: in.SkipTLSVerify,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	testCtx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if err := cli.TestConnection(testCtx); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "connexion S3 échouée : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminCreateS3Mount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in s3MountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := validateName(in.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom du montage invalide : " + err.Error()})
		return
	}
	pathStyle := true
	if in.PathStyle != nil {
		pathStyle = *in.PathStyle
	}
	validCfg, err := s3mount.ValidateConfig(s3mount.Config{
		Endpoint:      in.Endpoint,
		Bucket:        in.Bucket,
		Region:        in.Region,
		Prefix:        in.Prefix,
		AccessKey:     in.AccessKey,
		SecretKey:     in.SecretKey,
		PathStyle:     pathStyle,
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
	encSecret, err := s.s3Secrets.Encrypt(id, validCfg.SecretKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement clé S3 impossible"})
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	m := db.S3Mount{
		ID:            id,
		OwnerID:       u.ID,
		Name:          name,
		Endpoint:      validCfg.Endpoint,
		Bucket:        validCfg.Bucket,
		Region:        validCfg.Region,
		Prefix:        validCfg.Prefix,
		AccessKey:     validCfg.AccessKey,
		SecretKeyEnc:  encSecret,
		PathStyle:     validCfg.PathStyle,
		SkipTLSVerify: validCfg.SkipTLSVerify,
		ReadOnly:      in.ReadOnly,
		Enabled:       enabled,
		Visibility:    vis,
		TargetUserID:  targetUID,
		CreatedAt:     time.Now().Unix(),
	}
	if err := s.repo.CreateS3Mount(r.Context(), m); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement du montage impossible"})
		return
	}
	saved, err := s.repo.GetS3Mount(r.Context(), id)
	if err != nil {
		saved = m
	}
	s.audit(r, &u.ID, u.Username, "admin.s3.create", name+" ("+validCfg.Bucket+")", true)
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleAdminUpdateS3Mount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	existing, err := s.repo.GetS3Mount(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage S3 introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erreur interne"})
		return
	}

	var in s3MountInput
	if err := readJSON(w, r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := validateName(in.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nom du montage invalide : " + err.Error()})
		return
	}
	pathStyle := existing.PathStyle
	if in.PathStyle != nil {
		pathStyle = *in.PathStyle
	}
	plainSecret := in.SecretKey
	keepExistingSecret := plainSecret == ""
	if keepExistingSecret {
		dec, err := s.s3Secrets.Decrypt(existing.ID, existing.SecretKeyEnc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "déchiffrement secret existant impossible"})
			return
		}
		plainSecret = dec
	}

	validCfg, err := s3mount.ValidateConfig(s3mount.Config{
		Endpoint:      in.Endpoint,
		Bucket:        in.Bucket,
		Region:        in.Region,
		Prefix:        in.Prefix,
		AccessKey:     in.AccessKey,
		SecretKey:     plainSecret,
		PathStyle:     pathStyle,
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

	encSecret := existing.SecretKeyEnc
	if !keepExistingSecret {
		enc, err := s.s3Secrets.Encrypt(existing.ID, validCfg.SecretKey)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement clé S3 impossible"})
			return
		}
		encSecret = enc
	}

	existing.Name = name
	existing.Endpoint = validCfg.Endpoint
	existing.Bucket = validCfg.Bucket
	existing.Region = validCfg.Region
	existing.Prefix = validCfg.Prefix
	existing.AccessKey = validCfg.AccessKey
	existing.SecretKeyEnc = encSecret
	existing.PathStyle = validCfg.PathStyle
	existing.SkipTLSVerify = validCfg.SkipTLSVerify
	existing.ReadOnly = in.ReadOnly
	if in.Enabled != nil {
		existing.Enabled = *in.Enabled
	}
	existing.Visibility = vis
	existing.TargetUserID = targetUID

	updated, err := s.repo.UpdateS3Mount(r.Context(), existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour du montage impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.s3.update", name, true)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteS3Mount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.repo.DeleteS3Mount(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "montage S3 introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	s.audit(r, &u.ID, u.Username, "admin.s3.delete", id, true)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

/* ---------- Accès utilisateur aux montages S3 ---------- */

func (s *Server) handleListAccessibleMounts(w http.ResponseWriter, r *http.Request) {
	if !s.isS3Enabled(r.Context()) {
		writeJSON(w, http.StatusOK, map[string]any{"mounts": []s3MountSummary{}})
		return
	}
	u := currentUser(r)
	list, err := s.repo.ListAccessibleS3Mounts(r.Context(), u.ID, u.Role == "admin")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des montages impossible"})
		return
	}
	// N'expose jamais l'endpoint ni les clés aux utilisateurs dans la liste de navigation
	summaries := make([]s3MountSummary, 0, len(list))
	for _, m := range list {
		summaries = append(summaries, s3MountSummary{
			ID:         m.ID,
			Name:       m.Name,
			ReadOnly:   m.ReadOnly,
			Visibility: m.Visibility,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"mounts": summaries})
}

func (s *Server) handleS3List(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	m, cli, code, msg := s.resolveAccessibleMount(r.Context(), u, r.PathValue("id"), false)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	res, err := cli.List(r.Context(), r.URL.Query().Get("prefix"))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "lecture du bucket S3 impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mount": s3MountSummary{
			ID:         m.ID,
			Name:       m.Name,
			ReadOnly:   m.ReadOnly,
			Visibility: m.Visibility,
		},
		"prefix":  res.Prefix,
		"folders": res.Folders,
		"objects": res.Objects,
	})
}

func (s *Server) handleS3Upload(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}

	prefix := s3mount.CleanPrefix(r.URL.Query().Get("prefix"))
	maxUp := s.maxUploadBytes(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, maxUp+10<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "flux multipart requis"})
		return
	}
	var uploadedKey string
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
		sniffBuf := make([]byte, 512)
		nSniff, sErr := io.ReadFull(part, sniffBuf)
		if sErr != nil && !errors.Is(sErr, io.EOF) && !errors.Is(sErr, io.ErrUnexpectedEOF) {
			_ = part.Close()
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "lecture fichier échouée"})
			return
		}
		sniff := sniffBuf[:nSniff]
		ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
		if ct == "" {
			if nSniff > 0 {
				ct = http.DetectContentType(sniff)
			} else {
				ct = "application/octet-stream"
			}
		}
		if semi := strings.IndexByte(ct, ';'); semi >= 0 {
			ct = strings.TrimSpace(ct[:semi])
		}

		relKey := prefix + name
		limited := &io.LimitedReader{R: io.MultiReader(bytes.NewReader(sniff), part), N: maxUp + 1}
		// Passe contentLength=-1 pour streaming direct (simple PUT si <= 16 Mo, multipart auto au-delà)
		if err := cli.PutObject(r.Context(), relKey, limited, -1, ct); err != nil {
			_ = part.Close()
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "envoi vers S3 échoué : " + err.Error()})
			return
		}
		_ = part.Close()
		if limited.N == 0 {
			_ = cli.DeleteObject(r.Context(), relKey)
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "fichier trop volumineux"})
			return
		}
		uploadedKey = relKey
		break
	}
	if uploadedKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "champ fichier manquant"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"key": uploadedKey})
}

func (s *Server) handleS3CreateFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Prefix string `json:"prefix"`
		Name   string `json:"name"`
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
	created, err := cli.CreateFolder(r.Context(), req.Prefix, name)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "création du dossier S3 impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"prefix": created})
}

func (s *Server) handleS3Download(w http.ResponseWriter, r *http.Request) {
	s.serveS3Object(w, r, false)
}

func (s *Server) handleS3Preview(w http.ResponseWriter, r *http.Request) {
	s.serveS3Object(w, r, true)
}

func (s *Server) serveS3Object(w http.ResponseWriter, r *http.Request, inline bool) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleMount(r.Context(), u, r.PathValue("id"), false)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	cleanKey, err := s3mount.CleanKey(r.URL.Query().Get("key"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	fileName := path.Base(cleanKey)

	resp, err := cli.GetObject(r.Context(), cleanKey, r.Header.Get("Range"), r.Header.Get("If-None-Match"))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "lecture S3 impossible : " + err.Error()})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "objet S3 introuvable"})
		return
	}
	if resp.StatusCode == http.StatusNotModified {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if resp.StatusCode >= 300 {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "erreur S3 lors du téléchargement"})
		return
	}

	rawCT := resp.Header.Get("Content-Type")
	if rawCT == "" || rawCT == "application/octet-stream" {
		if byExt := mime.TypeByExtension(strings.ToLower(filepath.Ext(fileName))); byExt != "" {
			rawCT = byExt
		}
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

	for _, hdr := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(hdr); v != "" {
			w.Header().Set(hdr, v)
		}
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (s *Server) handleS3Rename(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Key     string `json:"key"`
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
	dst, err := cli.RenameObject(r.Context(), req.Key, newName)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "renommage S3 impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": dst})
}

func (s *Server) handleS3PutText(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Prefix  string `json:"prefix"`
		Name    string `json:"name"`
		Key     string `json:"key"`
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

	var targetKey string
	if strings.TrimSpace(req.Key) != "" {
		ck, err := s3mount.CleanKey(req.Key)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		targetKey = ck
	} else {
		name, err := validateName(req.Name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if !strings.Contains(name, ".") {
			name += ".md"
		}
		targetKey = s3mount.CleanPrefix(req.Prefix) + name
	}

	ext := strings.ToLower(filepath.Ext(targetKey))
	ct := "text/plain; charset=utf-8"
	if ext == ".md" || ext == ".markdown" {
		ct = "text/markdown; charset=utf-8"
	} else if byExt := mime.TypeByExtension(ext); byExt != "" {
		ct = byExt
	}
	data := []byte(req.Content)
	if err := cli.PutObject(r.Context(), targetKey, bytes.NewReader(data), int64(len(data)), ct); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "enregistrement S3 impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": targetKey, "size": len(data)})
}

func (s *Server) handleS3Delete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, cli, code, msg := s.resolveAccessibleMount(r.Context(), u, r.PathValue("id"), true)
	if code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	isDir := r.URL.Query().Get("isDir") == "1"
	key := r.URL.Query().Get("key")
	if isDir {
		n, err := cli.DeletePrefix(r.Context(), key)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "suppression du dossier S3 impossible : " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "removed": n})
		return
	}
	if err := cli.DeleteObject(r.Context(), key); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "suppression S3 impossible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
