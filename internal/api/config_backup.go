package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"

	"cloud/internal/auth"
	"cloud/internal/db"
)

const (
	configBackupFormat  = "flexycloud-config-backup"
	configBackupVersion = 1
	maxBackupPayload    = 16 << 20 // 16 Mo max
)

type encryptedBackupEnvelope struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	KDF        string `json:"kdf"`
	KDFTime    uint32 `json:"kdfTime"`
	KDFMemory  uint32 `json:"kdfMemory"`
	KDFThreads uint8  `json:"kdfThreads"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

type backupUser struct {
	Username     string `json:"username"`
	PasswordHash string `json:"passwordHash"`
	AuthProvider string `json:"authProvider"`
	Role         string `json:"role"`
	QuotaBytes   *int64 `json:"quotaBytes,omitempty"`
	Preferences  string `json:"preferences,omitempty"`
}

type backupS3Mount struct {
	Name          string `json:"name"`
	Endpoint      string `json:"endpoint"`
	Bucket        string `json:"bucket"`
	Region        string `json:"region"`
	Prefix        string `json:"prefix"`
	AccessKey     string `json:"accessKey"`
	SecretKey     string `json:"secretKey"`
	PathStyle     bool   `json:"pathStyle"`
	SkipTLSVerify bool   `json:"skipTlsVerify"`
	ReadOnly      bool   `json:"readOnly"`
	Enabled       bool   `json:"enabled"`
	Visibility    string `json:"visibility"`
	TargetUser    string `json:"targetUser,omitempty"`
}

type backupSFTPMount struct {
	Name            string `json:"name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	BasePath        string `json:"basePath"`
	AuthType        string `json:"authType"`
	Secret          string `json:"secret"`
	Passphrase      string `json:"passphrase,omitempty"`
	HostFingerprint string `json:"hostFingerprint"`
	ReadOnly        bool   `json:"readOnly"`
	Enabled         bool   `json:"enabled"`
	Visibility      string `json:"visibility"`
	TargetUser      string `json:"targetUser,omitempty"`
}

type backupWebDAVMount struct {
	Name          string `json:"name"`
	Endpoint      string `json:"endpoint"`
	BasePath      string `json:"basePath"`
	Username      string `json:"username"`
	Password      string `json:"password,omitempty"`
	SkipTLSVerify bool   `json:"skipTlsVerify"`
	ReadOnly      bool   `json:"readOnly"`
	Enabled       bool   `json:"enabled"`
	Visibility    string `json:"visibility"`
	TargetUser    string `json:"targetUser,omitempty"`
}

type configBackupPayload struct {
	ExportedAt         int64               `json:"exportedAt"`
	AppVersion         string              `json:"appVersion"`
	AppSettings        map[string]string   `json:"appSettings"`
	Users              []backupUser        `json:"users"`
	S3Mounts           []backupS3Mount     `json:"s3Mounts"`
	SFTPMounts         []backupSFTPMount   `json:"sftpMounts"`
	WebDAVMounts       []backupWebDAVMount `json:"webdavMounts"`
	SQLiteBackupBase64 string              `json:"sqliteBackupBase64,omitempty"`
}

type restoreSummary struct {
	SettingsRestored    int  `json:"settingsRestored"`
	UsersRestored       int  `json:"usersRestored"`
	S3Restored          int  `json:"s3Restored"`
	SFTPRestored        int  `json:"sftpRestored"`
	WebDAVRestored      int  `json:"webdavRestored"`
	HasDatabaseSnapshot bool `json:"hasDatabaseSnapshot"`
}

func encryptConfigBackup(payload configBackupPayload, passphrase string) ([]byte, error) {
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	if _, err := gz.Write(rawJSON); err != nil {
		_ = gz.Close()
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	const (
		kdfTime    uint32 = 2
		kdfMemory  uint32 = 64 * 1024
		kdfThreads uint8  = 4
	)
	key := argon2.IDKey([]byte(passphrase), salt, kdfTime, kdfMemory, kdfThreads, 32)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, gzBuf.Bytes(), []byte(configBackupFormat+":v1"))

	env := encryptedBackupEnvelope{
		Format:     configBackupFormat,
		Version:    configBackupVersion,
		KDF:        "argon2id",
		KDFTime:    kdfTime,
		KDFMemory:  kdfMemory,
		KDFThreads: kdfThreads,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	}
	return json.MarshalIndent(env, "", "  ")
}

func decryptConfigBackup(raw []byte, passphrase string) (configBackupPayload, error) {
	var env encryptedBackupEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return configBackupPayload{}, errors.New("fichier de sauvegarde illisible (JSON invalide)")
	}
	if env.Format != configBackupFormat || env.Version != configBackupVersion || env.KDF != "argon2id" {
		return configBackupPayload{}, errors.New("format de sauvegarde non reconnu")
	}
	if env.KDFTime == 0 || env.KDFTime > 10 || env.KDFMemory < 16*1024 || env.KDFMemory > 256*1024 || env.KDFThreads == 0 || env.KDFThreads > 16 {
		return configBackupPayload{}, errors.New("paramètres KDF hors limites")
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return configBackupPayload{}, errors.New("sel cryptographique invalide")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil || len(nonce) != 12 {
		return configBackupPayload{}, errors.New("nonce invalide")
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil || len(ct) < 16 {
		return configBackupPayload{}, errors.New("données chiffrées invalides")
	}

	release, ok := auth.AcquireArgonSlot()
	if !ok {
		return configBackupPayload{}, auth.ErrAuthBusy
	}
	defer release()

	key := argon2.IDKey([]byte(passphrase), salt, env.KDFTime, env.KDFMemory, env.KDFThreads, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return configBackupPayload{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return configBackupPayload{}, err
	}
	plainGZ, err := gcm.Open(nil, nonce, ct, []byte(configBackupFormat+":v1"))
	if err != nil {
		return configBackupPayload{}, errors.New("mot de passe incorrect ou sauvegarde corrompue")
	}

	gz, err := gzip.NewReader(bytes.NewReader(plainGZ))
	if err != nil {
		return configBackupPayload{}, errors.New("décompression de la sauvegarde impossible")
	}
	defer gz.Close()

	plainJSON, err := io.ReadAll(io.LimitReader(gz, maxBackupPayload+1))
	if err != nil || len(plainJSON) > maxBackupPayload {
		return configBackupPayload{}, errors.New("contenu de sauvegarde trop volumineux ou corrompu")
	}

	var payload configBackupPayload
	if err := json.Unmarshal(plainJSON, &payload); err != nil {
		return configBackupPayload{}, errors.New("structure de sauvegarde invalide")
	}
	return payload, nil
}

func (s *Server) buildConfigBackupPayload(ctx context.Context) (configBackupPayload, error) {
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return configBackupPayload{}, err
	}
	// Exclut la clé de blob du fond d'écran car les fichiers ne sont pas dans la sauvegarde config
	cleanSettings := make(map[string]string, len(settings))
	for k, v := range settings {
		if k == "login_bg_key" || k == "login_bg_ver" {
			continue
		}
		cleanSettings[k] = v
	}

	userSummaries, err := s.repo.ListUsersAdmin(ctx)
	if err != nil {
		return configBackupPayload{}, err
	}
	users := make([]backupUser, 0, len(userSummaries))
	for _, us := range userSummaries {
		u, err := s.repo.GetUserByID(ctx, us.ID)
		if err != nil {
			continue
		}
		users = append(users, backupUser{
			Username:     u.Username,
			PasswordHash: u.PasswordHash,
			AuthProvider: u.AuthProvider,
			Role:         u.Role,
			QuotaBytes:   u.QuotaBytes,
			Preferences:  u.Preferences,
		})
	}

	s3List, err := s.repo.ListAllS3Mounts(ctx)
	if err != nil {
		return configBackupPayload{}, err
	}
	s3Mounts := make([]backupS3Mount, 0, len(s3List))
	for _, m := range s3List {
		secret := ""
		if s.s3Secrets != nil && m.SecretKeyEnc != "" {
			if dec, dErr := s.s3Secrets.Decrypt(m.ID, m.SecretKeyEnc); dErr == nil {
				secret = dec
			}
		}
		s3Mounts = append(s3Mounts, backupS3Mount{
			Name:          m.Name,
			Endpoint:      m.Endpoint,
			Bucket:        m.Bucket,
			Region:        m.Region,
			Prefix:        m.Prefix,
			AccessKey:     m.AccessKey,
			SecretKey:     secret,
			PathStyle:     m.PathStyle,
			SkipTLSVerify: m.SkipTLSVerify,
			ReadOnly:      m.ReadOnly,
			Enabled:       m.Enabled,
			Visibility:    m.Visibility,
			TargetUser:    m.TargetUsername,
		})
	}

	sftpList, err := s.repo.ListAllSFTPMounts(ctx)
	if err != nil {
		return configBackupPayload{}, err
	}
	sftpMounts := make([]backupSFTPMount, 0, len(sftpList))
	for _, m := range sftpList {
		secret := ""
		passphrase := ""
		if s.s3Secrets != nil {
			if m.SecretEnc != "" {
				if dec, dErr := s.s3Secrets.Decrypt("sftp:"+m.ID, m.SecretEnc); dErr == nil {
					secret = dec
				}
			}
			if m.PassphraseEnc != "" {
				if dec, dErr := s.s3Secrets.Decrypt("sftp-pass:"+m.ID, m.PassphraseEnc); dErr == nil {
					passphrase = dec
				}
			}
		}
		sftpMounts = append(sftpMounts, backupSFTPMount{
			Name:            m.Name,
			Host:            m.Host,
			Port:            m.Port,
			Username:        m.Username,
			BasePath:        m.BasePath,
			AuthType:        m.AuthType,
			Secret:          secret,
			Passphrase:      passphrase,
			HostFingerprint: m.HostFingerprint,
			ReadOnly:        m.ReadOnly,
			Enabled:         m.Enabled,
			Visibility:      m.Visibility,
			TargetUser:      m.TargetUsername,
		})
	}

	wdList, err := s.repo.ListAllWebDAVMounts(ctx)
	if err != nil {
		return configBackupPayload{}, err
	}
	wdMounts := make([]backupWebDAVMount, 0, len(wdList))
	for _, m := range wdList {
		pass := ""
		if s.s3Secrets != nil && m.PasswordEnc != "" {
			if dec, dErr := s.s3Secrets.Decrypt("webdav:"+m.ID, m.PasswordEnc); dErr == nil {
				pass = dec
			}
		}
		wdMounts = append(wdMounts, backupWebDAVMount{
			Name:          m.Name,
			Endpoint:      m.Endpoint,
			BasePath:      m.BasePath,
			Username:      m.Username,
			Password:      pass,
			SkipTLSVerify: m.SkipTLSVerify,
			ReadOnly:      m.ReadOnly,
			Enabled:       m.Enabled,
			Visibility:    m.Visibility,
			TargetUser:    m.TargetUsername,
		})
	}

	// Instantané cohérent à chaud de la base SQLite (sans les fichiers binaires du stockage)
	var sqliteB64 string
	tmpDir := os.TempDir()
	if s.cfg.DataDir != "" {
		cacheDir := filepath.Join(s.cfg.DataDir, "cache")
		if mkErr := os.MkdirAll(cacheDir, 0o700); mkErr == nil {
			tmpDir = cacheDir
		}
	}
	tmpDB := filepath.Join(tmpDir, "fc-snap-"+uuid.NewString()+".db")
	if bErr := s.repo.BackupTo(ctx, tmpDB); bErr == nil {
		if rawDB, rErr := os.ReadFile(tmpDB); rErr == nil && len(rawDB) <= maxBackupPayload/2 {
			sqliteB64 = base64.StdEncoding.EncodeToString(rawDB)
		}
	}
	_ = os.Remove(tmpDB)

	return configBackupPayload{
		ExportedAt:         time.Now().Unix(),
		AppVersion:         AppVersion,
		AppSettings:        cleanSettings,
		Users:              users,
		S3Mounts:           s3Mounts,
		SFTPMounts:         sftpMounts,
		WebDAVMounts:       wdMounts,
		SQLiteBackupBase64: sqliteB64,
	}, nil
}

func (s *Server) applyConfigBackupPayload(ctx context.Context, payload configBackupPayload, ownerAdminID string) (restoreSummary, *db.User, error) {
	sum := restoreSummary{
		HasDatabaseSnapshot: payload.SQLiteBackupBase64 != "",
	}

	// 1. Restaurer les réglages globaux d'instance
	for k, v := range payload.AppSettings {
		k = strings.TrimSpace(k)
		if k == "" || k == "login_bg_key" || k == "login_bg_ver" {
			continue
		}
		if err := s.repo.SetAppSetting(ctx, k, v); err == nil {
			sum.SettingsRestored++
		}
	}

	// 2. Restaurer les utilisateurs (création si absent, mise à jour quota/préférences si déjà présent)
	var firstAdmin *db.User
	userIDByName := make(map[string]string)

	for _, bu := range payload.Users {
		uname := strings.TrimSpace(bu.Username)
		if !usernameRe.MatchString(uname) || bu.PasswordHash == "" {
			continue
		}
		role := bu.Role
		if role != "admin" && role != "user" {
			role = "user"
		}
		existing, err := s.repo.GetUserByUsername(ctx, uname)
		if err == nil {
			userIDByName[uname] = existing.ID
			if bu.Preferences != "" {
				_ = s.repo.UpdateUserPreferences(ctx, existing.ID, bu.Preferences)
			}
			if existing.Role == "admin" && firstAdmin == nil {
				cp := existing
				firstAdmin = &cp
			}
			sum.UsersRestored++
			continue
		}
		if !errors.Is(err, db.ErrNotFound) {
			continue
		}
		newU := db.User{
			ID:           uuid.NewString(),
			Username:     uname,
			PasswordHash: bu.PasswordHash,
			AuthProvider: "local",
			Role:         role,
			QuotaBytes:   bu.QuotaBytes,
		}
		if err := s.repo.CreateUser(ctx, newU); err != nil {
			continue
		}
		if bu.Preferences != "" {
			_ = s.repo.UpdateUserPreferences(ctx, newU.ID, bu.Preferences)
		}
		userIDByName[uname] = newU.ID
		if newU.Role == "admin" && firstAdmin == nil {
			cp := newU
			firstAdmin = &cp
		}
		sum.UsersRestored++
	}

	if ownerAdminID == "" && firstAdmin != nil {
		ownerAdminID = firstAdmin.ID
	}
	if ownerAdminID == "" {
		return sum, nil, errors.New("aucun compte administrateur trouvé dans la sauvegarde")
	}

	resolveTarget := func(targetUser string) *string {
		if targetUser == "" {
			return nil
		}
		if id, ok := userIDByName[targetUser]; ok {
			return &id
		}
		if u, err := s.repo.GetUserByUsername(ctx, targetUser); err == nil {
			return &u.ID
		}
		return nil
	}

	// 3. Restaurer les montages S3 (évite les doublons par nom)
	existingS3, _ := s.repo.ListAllS3Mounts(ctx)
	s3Names := make(map[string]bool, len(existingS3))
	for _, m := range existingS3 {
		s3Names[strings.ToLower(m.Name)] = true
	}
	for _, bm := range payload.S3Mounts {
		if bm.Name == "" || bm.Endpoint == "" || bm.Bucket == "" || s3Names[strings.ToLower(bm.Name)] {
			continue
		}
		id := uuid.NewString()
		encSecret := ""
		if s.s3Secrets != nil && bm.SecretKey != "" {
			enc, err := s.s3Secrets.Encrypt(id, bm.SecretKey)
			if err != nil {
				continue
			}
			encSecret = enc
		}
		m := db.S3Mount{
			ID:            id,
			OwnerID:       ownerAdminID,
			Name:          bm.Name,
			Endpoint:      bm.Endpoint,
			Bucket:        bm.Bucket,
			Region:        bm.Region,
			Prefix:        bm.Prefix,
			AccessKey:     bm.AccessKey,
			SecretKeyEnc:  encSecret,
			PathStyle:     bm.PathStyle,
			SkipTLSVerify: bm.SkipTLSVerify,
			ReadOnly:      bm.ReadOnly,
			Enabled:       bm.Enabled,
			Visibility:    bm.Visibility,
			TargetUserID:  resolveTarget(bm.TargetUser),
		}
		if err := s.repo.CreateS3Mount(ctx, m); err == nil {
			s3Names[strings.ToLower(bm.Name)] = true
			sum.S3Restored++
		}
	}

	// 4. Restaurer les montages SFTP
	existingSFTP, _ := s.repo.ListAllSFTPMounts(ctx)
	sftpNames := make(map[string]bool, len(existingSFTP))
	for _, m := range existingSFTP {
		sftpNames[strings.ToLower(m.Name)] = true
	}
	for _, bm := range payload.SFTPMounts {
		if bm.Name == "" || bm.Host == "" || bm.Username == "" || sftpNames[strings.ToLower(bm.Name)] {
			continue
		}
		id := uuid.NewString()
		encSecret := ""
		encPass := ""
		if s.s3Secrets != nil {
			if bm.Secret != "" {
				enc, err := s.s3Secrets.Encrypt("sftp:"+id, bm.Secret)
				if err != nil {
					continue
				}
				encSecret = enc
			}
			if bm.Passphrase != "" {
				enc, err := s.s3Secrets.Encrypt("sftp-pass:"+id, bm.Passphrase)
				if err != nil {
					continue
				}
				encPass = enc
			}
		}
		m := db.SFTPMount{
			ID:              id,
			OwnerID:         ownerAdminID,
			Name:            bm.Name,
			Host:            bm.Host,
			Port:            bm.Port,
			Username:        bm.Username,
			BasePath:        bm.BasePath,
			AuthType:        bm.AuthType,
			SecretEnc:       encSecret,
			PassphraseEnc:   encPass,
			HostFingerprint: bm.HostFingerprint,
			ReadOnly:        bm.ReadOnly,
			Enabled:         bm.Enabled,
			Visibility:      bm.Visibility,
			TargetUserID:    resolveTarget(bm.TargetUser),
		}
		if err := s.repo.CreateSFTPMount(ctx, m); err == nil {
			sftpNames[strings.ToLower(bm.Name)] = true
			sum.SFTPRestored++
		}
	}

	// 5. Restaurer les montages WebDAV externes
	existingWD, _ := s.repo.ListAllWebDAVMounts(ctx)
	wdNames := make(map[string]bool, len(existingWD))
	for _, m := range existingWD {
		wdNames[strings.ToLower(m.Name)] = true
	}
	for _, bm := range payload.WebDAVMounts {
		if bm.Name == "" || bm.Endpoint == "" || wdNames[strings.ToLower(bm.Name)] {
			continue
		}
		id := uuid.NewString()
		encPass := ""
		if s.s3Secrets != nil && bm.Password != "" {
			enc, err := s.s3Secrets.Encrypt("webdav:"+id, bm.Password)
			if err != nil {
				continue
			}
			encPass = enc
		}
		m := db.WebDAVMount{
			ID:            id,
			OwnerID:       ownerAdminID,
			Name:          bm.Name,
			Endpoint:      bm.Endpoint,
			BasePath:      bm.BasePath,
			Username:      bm.Username,
			PasswordEnc:   encPass,
			SkipTLSVerify: bm.SkipTLSVerify,
			ReadOnly:      bm.ReadOnly,
			Enabled:       bm.Enabled,
			Visibility:    bm.Visibility,
			TargetUserID:  resolveTarget(bm.TargetUser),
		}
		if err := s.repo.CreateWebDAVMount(ctx, m); err == nil {
			wdNames[strings.ToLower(bm.Name)] = true
			sum.WebDAVRestored++
		}
	}

	return sum, firstAdmin, nil
}

func (s *Server) handleAdminExportConfigBackup(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	var body struct {
		Passphrase string `json:"passphrase"`
	}
	if err := readJSONLimit(w, r, &body, maxBackupPayload+64*1024); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.Passphrase) < 8 || len(body.Passphrase) > 256 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe de chiffrement : 8 caractères minimum"})
		return
	}

	payload, err := s.buildConfigBackupPayload(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "collecte des paramètres impossible"})
		return
	}
	encrypted, err := encryptConfigBackup(payload, body.Passphrase)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement de la sauvegarde impossible"})
		return
	}

	filename := fmt.Sprintf("flexycloud-config-%s.fcbackup", time.Now().UTC().Format("20060102-150405"))
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.backup.config", filename, true)

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(encrypted)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encrypted)
}

func (s *Server) handleAdminRestoreConfigBackup(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	var body struct {
		Passphrase string `json:"passphrase"`
		Backup     string `json:"backup"`
	}
	if err := readJSONLimit(w, r, &body, maxBackupPayload+64*1024); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.Passphrase) < 8 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe de déchiffrement requis (8 caractères min.)"})
		return
	}
	if len(body.Backup) == 0 || len(body.Backup) > maxBackupPayload {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "fichier de sauvegarde vide ou trop volumineux"})
		return
	}

	payload, err := decryptConfigBackup([]byte(body.Backup), body.Passphrase)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	sum, _, err := s.applyConfigBackupPayload(r.Context(), payload, actor.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.backup.restore",
		fmt.Sprintf("%d réglages, %d comptes, %d S3, %d SFTP, %d WebDAV",
			sum.SettingsRestored, sum.UsersRestored, sum.S3Restored, sum.SFTPRestored, sum.WebDAVRestored),
		true,
	)
	writeJSON(w, http.StatusOK, map[string]any{"restored": true, "summary": sum})
}

// handleSetupRestore permet de restaurer directement une sauvegarde chiffrée .fcbackup
// depuis l'assistant de première installation (protégé par le code d'installation).
func (s *Server) handleSetupRestore(w http.ResponseWriter, r *http.Request) {
	if !s.auth.SetupPending() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": auth.ErrSetupDone.Error()})
		return
	}
	ip := s.clientIP(r)
	if !s.limiter.Reserve("setup:" + ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop d'essais, réessayez dans 15 minutes"})
		return
	}

	var body struct {
		Code       string `json:"code"`
		Passphrase string `json:"passphrase"`
		Backup     string `json:"backup"`
	}
	if err := readJSONLimit(w, r, &body, maxBackupPayload+64*1024); err != nil {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if !s.auth.VerifySetupCode(body.Code) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "code d'installation incorrect (consultez docker logs)"})
		return
	}
	if len(body.Passphrase) < 8 {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mot de passe de déchiffrement requis"})
		return
	}
	if len(body.Backup) == 0 || len(body.Backup) > maxBackupPayload {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "fichier de sauvegarde invalide"})
		return
	}

	payload, err := decryptConfigBackup([]byte(body.Backup), body.Passphrase)
	if err != nil {
		s.limiter.Release("setup:" + ip)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	sum, adminUser, err := s.applyConfigBackupPayload(r.Context(), payload, "")
	if err != nil || adminUser == nil {
		s.limiter.Release("setup:" + ip)
		msg := "restauration impossible"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}

	s.auth.CompleteSetup()
	s.limiter.Clear("setup:" + ip)

	tok, err := s.auth.StartSession(r.Context(), adminUser.ID, ip, r.UserAgent())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session impossible"})
		return
	}
	s.auth.SetSessionCookie(w, tok, s.isHTTPS(r))
	uid := adminUser.ID
	s.audit(r, &uid, adminUser.Username, "auth.setup", "restauration sauvegarde chiffrée", true)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":    *adminUser,
		"summary": sum,
	})
}
