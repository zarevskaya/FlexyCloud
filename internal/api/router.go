package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cloud/internal/auth"
	"cloud/internal/config"
	"cloud/internal/db"
	"cloud/internal/s3mount"
	"cloud/internal/storage"
	"cloud/internal/thumb"
)

type ctxKey string

const (
	ctxUserKey      ctxKey = "user"
	ctxTokenHashKey ctxKey = "tokenHash"
)

type Server struct {
	cfg       config.Config
	repo      db.Repository
	store     storage.StorageBackend
	auth      *auth.Manager
	limiter   *auth.RateLimiter
	totpGuard *auth.TOTPReplayGuard
	thumbs    *thumb.Cache
	davLocks  *davLockManager
	s3Secrets       *s3mount.SecretBox
	syncMgr         *syncManager
	passkeys        *passkeySessionStore
	chunkCompleting sync.Map
	startedAt       time.Time
	log       *slog.Logger
	mux       *http.ServeMux
}

func NewServer(cfg config.Config, repo db.Repository, store storage.StorageBackend, authMgr *auth.Manager, log *slog.Logger) *Server {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	var tc *thumb.Cache
	if cfg.DataDir != "" {
		if c, err := thumb.NewCache(filepath.Join(cfg.DataDir, "cache", "thumbs")); err == nil {
			tc = c
		} else if log != nil {
			log.Warn("cache miniatures désactivé", "error", err)
		}
	}
	s3Box, err := s3mount.NewSecretBox(cfg.DataDir, os.Getenv("MOUNT_MASTER_KEY"))
	if err != nil && log != nil {
		log.Warn("coffre chiffrement S3 indisponible", "error", err)
	}
	s := &Server{
		cfg:       cfg,
		repo:      repo,
		store:     store,
		auth:      authMgr,
		limiter:   auth.NewRateLimiter(),
		totpGuard: auth.NewTOTPReplayGuard(),
		thumbs:    tc,
		davLocks:  newDAVLockManager(),
		s3Secrets: s3Box,
		syncMgr:   newSyncManager(),
		passkeys:  newPasskeySessionStore(),
		startedAt: time.Now(),
		log:       log,
		mux:       http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	// Santé, PWA manifest, branding & authentification (publiques)
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /manifest.webmanifest", s.handleManifest)
	s.mux.HandleFunc("GET /api/v1/branding", s.handleGetBranding)
	s.mux.HandleFunc("GET /api/v1/branding/wallpaper", s.handleGetLoginWallpaper)
	s.mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/v1/auth/setup", s.handleSetup)
	s.mux.HandleFunc("POST /api/v1/auth/setup/restore", s.handleSetupRestore)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/passkey/login/begin", s.handlePasskeyLoginBegin)
	s.mux.HandleFunc("POST /api/v1/auth/passkey/login/finish", s.handlePasskeyLoginFinish)
	s.mux.HandleFunc("GET /api/v1/auth/oidc/login", s.handleOIDCLogin)
	s.mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.handleOIDCCallback)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)

	// Partages publics (accès sans session, protégés par jeton 192 bits + mot de passe optionnel)
	s.mux.HandleFunc("GET /api/v1/public/shares/{token}", s.handlePublicShareInfo)
	s.mux.HandleFunc("POST /api/v1/public/shares/{token}/unlock", s.handlePublicShareUnlock)
	s.mux.HandleFunc("GET /api/v1/public/shares/{token}/download", s.handlePublicShareDownload)
	s.mux.HandleFunc("GET /api/v1/public/shares/{token}/preview", s.handlePublicSharePreview)

	// Liens de dépôt public (File Drop : boîte aveugle sécurisée)
	s.mux.HandleFunc("GET /api/v1/public/drops/{token}", s.handlePublicDropInfo)
	s.mux.HandleFunc("POST /api/v1/public/drops/{token}/unlock", s.handlePublicDropUnlock)
	s.mux.HandleFunc("POST /api/v1/public/drops/{token}/upload", s.handlePublicDropUpload)

	// Routes protégées
	s.mux.Handle("GET /api/v1/auth/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	s.mux.Handle("GET /api/v1/dashboard", s.requireAuth(http.HandlerFunc(s.handleDashboard)))
	s.mux.Handle("GET /api/v1/storage/analyze", s.requireAuth(http.HandlerFunc(s.handleStorageAnalyze)))
	s.mux.Handle("GET /api/v1/files", s.requireAuth(http.HandlerFunc(s.handleList)))
	s.mux.Handle("POST /api/v1/files", s.requireAuth(http.HandlerFunc(s.handleUpload)))
	s.mux.Handle("POST /api/v1/uploads/init", s.requireAuth(http.HandlerFunc(s.handleChunkUploadInit)))
	s.mux.Handle("PUT /api/v1/uploads/{id}/chunk/{index}", s.requireAuth(http.HandlerFunc(s.handleChunkUploadPart)))
	s.mux.Handle("POST /api/v1/uploads/{id}/complete", s.requireAuth(http.HandlerFunc(s.handleChunkUploadComplete)))
	s.mux.Handle("DELETE /api/v1/uploads/{id}", s.requireAuth(http.HandlerFunc(s.handleChunkUploadAbort)))
	s.mux.Handle("GET /api/v1/photos", s.requireAuth(http.HandlerFunc(s.handleListPhotos)))
	s.mux.Handle("POST /api/v1/files/text", s.requireAuth(http.HandlerFunc(s.handleCreateTextFile)))
	s.mux.Handle("PATCH /api/v1/files/{id}", s.requireAuth(http.HandlerFunc(s.handleUpdateFile)))
	s.mux.Handle("PUT /api/v1/files/{id}/content", s.requireAuth(http.HandlerFunc(s.handleUpdateFileContent)))
	s.mux.Handle("PUT /api/v1/files/{id}/star", s.requireAuth(http.HandlerFunc(s.handleStarFile)))
	s.mux.Handle("POST /api/v1/files/{id}/extract", s.requireAuth(http.HandlerFunc(s.handleExtractZip)))
	s.mux.Handle("PUT /api/v1/files/{id}/tags", s.requireAuth(http.HandlerFunc(s.handleSetFileTags)))
	s.mux.Handle("GET /api/v1/files/{id}/versions", s.requireAuth(http.HandlerFunc(s.handleListFileVersions)))
	s.mux.Handle("POST /api/v1/files/{id}/versions/{verId}/restore", s.requireAuth(http.HandlerFunc(s.handleRestoreFileVersion)))
	s.mux.Handle("GET /api/v1/files/{id}/versions/{verId}/download", s.requireAuth(http.HandlerFunc(s.handleDownloadFileVersion)))
	s.mux.Handle("DELETE /api/v1/files/{id}/versions/{verId}", s.requireAuth(http.HandlerFunc(s.handleDeleteFileVersion)))
	s.mux.Handle("GET /api/v1/tags", s.requireAuth(http.HandlerFunc(s.handleListTags)))
	s.mux.Handle("POST /api/v1/tags", s.requireAuth(http.HandlerFunc(s.handleCreateTag)))
	s.mux.Handle("DELETE /api/v1/tags/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteTag)))
	s.mux.Handle("GET /api/v1/files/{id}/download", s.requireAuth(http.HandlerFunc(s.handleDownload)))
	s.mux.Handle("GET /api/v1/files/{id}/preview", s.requireAuth(http.HandlerFunc(s.handlePreview)))
	s.mux.Handle("GET /api/v1/files/{id}/thumb", s.requireAuth(http.HandlerFunc(s.handleThumb)))
	s.mux.Handle("DELETE /api/v1/files/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteFile)))
	s.mux.Handle("GET /api/v1/folders", s.requireAuth(http.HandlerFunc(s.handleListAllFolders)))
	s.mux.Handle("POST /api/v1/folders", s.requireAuth(http.HandlerFunc(s.handleCreateFolder)))
	s.mux.Handle("POST /api/v1/folders/ensure-path", s.requireAuth(http.HandlerFunc(s.handleEnsureFolderPath)))
	s.mux.Handle("PATCH /api/v1/folders/{id}", s.requireAuth(http.HandlerFunc(s.handleUpdateFolder)))
	s.mux.Handle("PUT /api/v1/folders/{id}/star", s.requireAuth(http.HandlerFunc(s.handleStarFolder)))
	s.mux.Handle("DELETE /api/v1/folders/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteFolder)))
	s.mux.Handle("GET /api/v1/folders/{id}/archive", s.requireAuth(http.HandlerFunc(s.handleFolderArchive)))
	s.mux.Handle("POST /api/v1/batch/trash", s.requireAuth(http.HandlerFunc(s.handleBatchTrash)))
	s.mux.Handle("POST /api/v1/batch/move", s.requireAuth(http.HandlerFunc(s.handleBatchMove)))
	s.mux.Handle("POST /api/v1/batch/archive", s.requireAuth(http.HandlerFunc(s.handleBatchArchive)))
	s.mux.Handle("GET /api/v1/trash", s.requireAuth(http.HandlerFunc(s.handleListTrash)))
	s.mux.Handle("POST /api/v1/trash/restore", s.requireAuth(http.HandlerFunc(s.handleRestoreTrash)))
	s.mux.Handle("DELETE /api/v1/trash/{kind}/{id}", s.requireAuth(http.HandlerFunc(s.handlePurgeTrashItem)))
	s.mux.Handle("DELETE /api/v1/trash", s.requireAuth(http.HandlerFunc(s.handleEmptyTrash)))
	s.mux.Handle("GET /api/v1/search", s.requireAuth(http.HandlerFunc(s.handleSearch)))
	s.mux.Handle("GET /api/v1/favorites", s.requireAuth(http.HandlerFunc(s.handleListFavorites)))

	// Partages (propriétaire)
	s.mux.Handle("GET /api/v1/shares", s.requireAuth(http.HandlerFunc(s.handleListShares)))
	s.mux.Handle("POST /api/v1/shares", s.requireAuth(http.HandlerFunc(s.handleCreateShare)))
	s.mux.Handle("DELETE /api/v1/shares/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteShare)))
	s.mux.Handle("GET /api/v1/drops", s.requireAuth(http.HandlerFunc(s.handleListDrops)))
	s.mux.Handle("POST /api/v1/drops", s.requireAuth(http.HandlerFunc(s.handleCreateDrop)))
	s.mux.Handle("DELETE /api/v1/drops/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteDrop)))

	// Partages internes entre utilisateurs
	s.mux.Handle("GET /api/v1/users/directory", s.requireAuth(http.HandlerFunc(s.handleUserDirectory)))
	s.mux.Handle("GET /api/v1/user-shares", s.requireAuth(http.HandlerFunc(s.handleListUserSharesSent)))
	s.mux.Handle("POST /api/v1/user-shares", s.requireAuth(http.HandlerFunc(s.handleCreateUserShare)))
	s.mux.Handle("PATCH /api/v1/user-shares/{id}", s.requireAuth(http.HandlerFunc(s.handleUpdateUserShare)))
	s.mux.Handle("DELETE /api/v1/user-shares/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteUserShare)))
	s.mux.Handle("GET /api/v1/shared-with-me", s.requireAuth(http.HandlerFunc(s.handleListSharedWithMe)))
	s.mux.Handle("GET /api/v1/shared-with-me/{shareId}/list", s.requireAuth(http.HandlerFunc(s.handleSharedWithMeList)))
	s.mux.Handle("GET /api/v1/shared-with-me/{shareId}/download", s.requireAuth(http.HandlerFunc(s.handleSharedWithMeDownload)))
	s.mux.Handle("POST /api/v1/shared-with-me/{shareId}/upload", s.requireAuth(http.HandlerFunc(s.handleSharedWithMeUpload)))

	// Sécurité du compte (mot de passe, 2FA TOTP, sessions actives, journal d'activité)
	s.mux.Handle("POST /api/v1/account/password", s.requireAuth(http.HandlerFunc(s.handleChangePassword)))
	s.mux.Handle("GET /api/v1/account/sessions", s.requireAuth(http.HandlerFunc(s.handleListSessions)))
	s.mux.Handle("DELETE /api/v1/account/sessions/{id}", s.requireAuth(http.HandlerFunc(s.handleRevokeSession)))
	s.mux.Handle("DELETE /api/v1/account/sessions", s.requireAuth(http.HandlerFunc(s.handleRevokeOtherSessions)))
	s.mux.Handle("GET /api/v1/account/audit", s.requireAuth(http.HandlerFunc(s.handleListAudit)))
	s.mux.Handle("GET /api/v1/account/preferences", s.requireAuth(http.HandlerFunc(s.handleGetPreferences)))
	s.mux.Handle("PATCH /api/v1/account/preferences", s.requireAuth(http.HandlerFunc(s.handleUpdatePreferences)))
	s.mux.Handle("POST /api/v1/account/wallpaper", s.requireAuth(http.HandlerFunc(s.handleUploadUserWallpaper)))
	s.mux.Handle("GET /api/v1/account/wallpaper", s.requireAuth(http.HandlerFunc(s.handleGetUserWallpaper)))
	s.mux.Handle("DELETE /api/v1/account/wallpaper", s.requireAuth(http.HandlerFunc(s.handleDeleteUserWallpaper)))
	s.mux.Handle("POST /api/v1/account/totp/setup", s.requireAuth(http.HandlerFunc(s.handleTOTPSetup)))
	s.mux.Handle("GET /api/v1/account/passkeys", s.requireAuth(http.HandlerFunc(s.handleListPasskeys)))
	s.mux.Handle("POST /api/v1/account/passkeys/register/begin", s.requireAuth(http.HandlerFunc(s.handlePasskeyRegisterBegin)))
	s.mux.Handle("POST /api/v1/account/passkeys/register/finish", s.requireAuth(http.HandlerFunc(s.handlePasskeyRegisterFinish)))
	s.mux.Handle("PATCH /api/v1/account/passkeys/{id}", s.requireAuth(http.HandlerFunc(s.handleRenamePasskey)))
	s.mux.Handle("DELETE /api/v1/account/passkeys/{id}", s.requireAuth(http.HandlerFunc(s.handleDeletePasskey)))
	s.mux.Handle("POST /api/v1/account/totp/enable", s.requireAuth(http.HandlerFunc(s.handleTOTPEnable)))
	s.mux.Handle("POST /api/v1/account/totp/disable", s.requireAuth(http.HandlerFunc(s.handleTOTPDisable)))
	s.mux.Handle("GET /api/v1/account/app-passwords", s.requireAuth(http.HandlerFunc(s.handleListAppPasswords)))
	s.mux.Handle("POST /api/v1/account/app-passwords", s.requireAuth(http.HandlerFunc(s.handleCreateAppPassword)))
	s.mux.Handle("DELETE /api/v1/account/app-passwords/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteAppPassword)))

	// Administration multi-utilisateurs, quotas, branding & WebDAV opt-in
	s.mux.Handle("GET /api/v1/admin/users", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminListUsers))))
	s.mux.Handle("POST /api/v1/admin/users", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminCreateUser))))
	s.mux.Handle("PATCH /api/v1/admin/users/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateUser))))
	s.mux.Handle("DELETE /api/v1/admin/users/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteUser))))
	s.mux.Handle("PATCH /api/v1/admin/branding", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleUpdateBranding))))
	s.mux.Handle("POST /api/v1/admin/branding/wallpaper", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleUploadLoginWallpaper))))
	s.mux.Handle("DELETE /api/v1/admin/branding/wallpaper", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleDeleteLoginWallpaper))))
	s.mux.Handle("POST /api/v1/admin/backup/db", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminBackupDB))))
	s.mux.Handle("POST /api/v1/admin/backup/config", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminExportConfigBackup))))
	s.mux.Handle("POST /api/v1/admin/backup/restore", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminRestoreConfigBackup))))
	s.mux.Handle("GET /api/v1/admin/limits", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminGetLimits))))
	s.mux.Handle("PATCH /api/v1/admin/limits", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateLimits))))
	s.mux.Handle("GET /api/v1/admin/antivirus", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminGetAntivirus))))
	s.mux.Handle("PATCH /api/v1/admin/antivirus", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateAntivirus))))
	s.mux.Handle("POST /api/v1/admin/antivirus/test", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminTestAntivirus))))
	s.mux.Handle("POST /api/v1/admin/antivirus/scan", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminTriggerAntivirusScan))))
	s.mux.Handle("POST /api/v1/admin/antivirus/update-db", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateAntivirusDB))))
	s.mux.Handle("GET /api/v1/admin/notifications", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminGetNotifications))))
	s.mux.Handle("PATCH /api/v1/admin/notifications", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateNotifications))))
	s.mux.Handle("POST /api/v1/admin/notifications/test", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminTestNotification))))
	s.mux.Handle("GET /api/v1/admin/oidc", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminGetOIDC))))
	s.mux.Handle("PATCH /api/v1/admin/oidc", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateOIDC))))
	s.mux.Handle("POST /api/v1/admin/oidc/test", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminTestOIDC))))
	s.mux.Handle("PATCH /api/v1/admin/webdav", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminToggleWebDAV))))

	// Montages S3 externes (gestion admin + opt-in global + pause par montage + parcours utilisateur)
	s.mux.Handle("PATCH /api/v1/admin/s3", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminToggleS3Global))))
	s.mux.Handle("GET /api/v1/admin/mounts", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminListS3Mounts))))
	s.mux.Handle("POST /api/v1/admin/mounts/test", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminTestS3Mount))))
	s.mux.Handle("POST /api/v1/admin/mounts", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminCreateS3Mount))))
	s.mux.Handle("PATCH /api/v1/admin/mounts/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateS3Mount))))
	s.mux.Handle("PATCH /api/v1/admin/mounts/{id}/toggle", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminToggleS3Mount))))
	s.mux.Handle("DELETE /api/v1/admin/mounts/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteS3Mount))))

	s.mux.Handle("GET /api/v1/mounts", s.requireAuth(http.HandlerFunc(s.handleListAccessibleMounts)))
	s.mux.Handle("GET /api/v1/mounts/{id}/list", s.requireAuth(http.HandlerFunc(s.handleS3List)))
	s.mux.Handle("POST /api/v1/mounts/{id}/upload", s.requireAuth(http.HandlerFunc(s.handleS3Upload)))
	s.mux.Handle("POST /api/v1/mounts/{id}/folder", s.requireAuth(http.HandlerFunc(s.handleS3CreateFolder)))
	s.mux.Handle("GET /api/v1/mounts/{id}/download", s.requireAuth(http.HandlerFunc(s.handleS3Download)))
	s.mux.Handle("GET /api/v1/mounts/{id}/preview", s.requireAuth(http.HandlerFunc(s.handleS3Preview)))
	s.mux.Handle("POST /api/v1/mounts/{id}/rename", s.requireAuth(http.HandlerFunc(s.handleS3Rename)))
	s.mux.Handle("PUT /api/v1/mounts/{id}/text", s.requireAuth(http.HandlerFunc(s.handleS3PutText)))
	s.mux.Handle("DELETE /api/v1/mounts/{id}/object", s.requireAuth(http.HandlerFunc(s.handleS3Delete)))

	// Montages SFTP externes (opt-in global + empreinte SSH stricte + pause par montage)
	s.mux.Handle("PATCH /api/v1/admin/sftp", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminToggleSFTPGlobal))))
	s.mux.Handle("GET /api/v1/admin/sftp-mounts", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminListSFTPMounts))))
	s.mux.Handle("POST /api/v1/admin/sftp-mounts/probe", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminProbeSFTP))))
	s.mux.Handle("POST /api/v1/admin/sftp-mounts/test", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminTestSFTPMount))))
	s.mux.Handle("POST /api/v1/admin/sftp-mounts", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminCreateSFTPMount))))
	s.mux.Handle("PATCH /api/v1/admin/sftp-mounts/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateSFTPMount))))
	s.mux.Handle("PATCH /api/v1/admin/sftp-mounts/{id}/toggle", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminToggleSFTPMount))))
	s.mux.Handle("DELETE /api/v1/admin/sftp-mounts/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteSFTPMount))))

	s.mux.Handle("GET /api/v1/sftp-mounts", s.requireAuth(http.HandlerFunc(s.handleListAccessibleSFTPMounts)))
	s.mux.Handle("GET /api/v1/sftp-mounts/{id}/list", s.requireAuth(http.HandlerFunc(s.handleSFTPList)))
	s.mux.Handle("POST /api/v1/sftp-mounts/{id}/upload", s.requireAuth(http.HandlerFunc(s.handleSFTPUpload)))
	s.mux.Handle("POST /api/v1/sftp-mounts/{id}/folder", s.requireAuth(http.HandlerFunc(s.handleSFTPCreateFolder)))
	s.mux.Handle("GET /api/v1/sftp-mounts/{id}/download", s.requireAuth(http.HandlerFunc(s.handleSFTPDownload)))
	s.mux.Handle("GET /api/v1/sftp-mounts/{id}/preview", s.requireAuth(http.HandlerFunc(s.handleSFTPPreview)))
	s.mux.Handle("POST /api/v1/sftp-mounts/{id}/rename", s.requireAuth(http.HandlerFunc(s.handleSFTPRename)))
	s.mux.Handle("PUT /api/v1/sftp-mounts/{id}/text", s.requireAuth(http.HandlerFunc(s.handleSFTPPutText)))
	s.mux.Handle("DELETE /api/v1/sftp-mounts/{id}/entry", s.requireAuth(http.HandlerFunc(s.handleSFTPDelete)))

	// Montages WebDAV externes (opt-in global + pause par montage + visibilité)
	s.mux.Handle("PATCH /api/v1/admin/external-webdav", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminToggleWebDAVMountsGlobal))))
	s.mux.Handle("GET /api/v1/admin/webdav-mounts", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminListWebDAVMounts))))
	s.mux.Handle("POST /api/v1/admin/webdav-mounts/test", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminTestWebDAVMount))))
	s.mux.Handle("POST /api/v1/admin/webdav-mounts", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminCreateWebDAVMount))))
	s.mux.Handle("PATCH /api/v1/admin/webdav-mounts/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateWebDAVMount))))
	s.mux.Handle("PATCH /api/v1/admin/webdav-mounts/{id}/toggle", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminToggleWebDAVMount))))
	s.mux.Handle("DELETE /api/v1/admin/webdav-mounts/{id}", s.requireAuth(s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteWebDAVMount))))

	s.mux.Handle("GET /api/v1/webdav-mounts", s.requireAuth(http.HandlerFunc(s.handleListAccessibleWebDAVMounts)))
	s.mux.Handle("GET /api/v1/webdav-mounts/{id}/list", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountList)))
	s.mux.Handle("POST /api/v1/webdav-mounts/{id}/upload", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountUpload)))
	s.mux.Handle("POST /api/v1/webdav-mounts/{id}/folder", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountCreateFolder)))
	s.mux.Handle("GET /api/v1/webdav-mounts/{id}/download", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountDownload)))
	s.mux.Handle("GET /api/v1/webdav-mounts/{id}/preview", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountPreview)))
	s.mux.Handle("POST /api/v1/webdav-mounts/{id}/rename", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountRename)))
	s.mux.Handle("PUT /api/v1/webdav-mounts/{id}/text", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountPutText)))
	s.mux.Handle("DELETE /api/v1/webdav-mounts/{id}/entry", s.requireAuth(http.HandlerFunc(s.handleWebDAVMountDelete)))

	// Synchronisations planifiées / temps réel (uni & bidirectionnelles, chiffrées)
	s.mux.Handle("GET /api/v1/sync-jobs", s.requireAuth(http.HandlerFunc(s.handleListSyncJobs)))
	s.mux.Handle("POST /api/v1/sync-jobs", s.requireAuth(http.HandlerFunc(s.handleCreateSyncJob)))
	s.mux.Handle("POST /api/v1/sync-jobs/run-all", s.requireAuth(http.HandlerFunc(s.handleRunAllSyncJobs)))
	s.mux.Handle("PATCH /api/v1/sync-jobs/{id}", s.requireAuth(http.HandlerFunc(s.handleUpdateSyncJob)))
	s.mux.Handle("DELETE /api/v1/sync-jobs/{id}", s.requireAuth(http.HandlerFunc(s.handleDeleteSyncJob)))
	s.mux.Handle("POST /api/v1/sync-jobs/{id}/run", s.requireAuth(http.HandlerFunc(s.handleRunSyncJob)))
	s.mux.Handle("POST /api/v1/sync-jobs/{id}/dry-run", s.requireAuth(http.HandlerFunc(s.handleDryRunSyncJob)))
	s.mux.Handle("POST /api/v1/sync-jobs/{id}/reset-state", s.requireAuth(http.HandlerFunc(s.handleResetSyncJobState)))
	s.mux.Handle("GET /api/v1/sync-jobs/{id}/browse", s.requireAuth(http.HandlerFunc(s.handleBrowseSyncJob)))
	s.mux.Handle("GET /api/v1/sync-jobs/{id}/download", s.requireAuth(http.HandlerFunc(s.handleDownloadSyncJobFile)))
	s.mux.Handle("POST /api/v1/sync-jobs/{id}/restore", s.requireAuth(http.HandlerFunc(s.handleRestoreSyncJobFiles)))
	s.mux.Handle("POST /api/v1/sync-jobs/{id}/cancel", s.requireAuth(http.HandlerFunc(s.handleCancelSyncJob)))
	s.mux.Handle("GET /api/v1/sync-jobs/{id}/runs", s.requireAuth(http.HandlerFunc(s.handleListSyncJobRuns)))

	// Service WebDAV opt-in (désactivé par défaut tant que non activé dans Paramètres)
	s.mux.HandleFunc("/dav", s.handleWebDAV)
	s.mux.HandleFunc("/dav/", s.handleWebDAV)

	// Frontend React embarqué
	s.mux.Handle("/", spaHandler())
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.setSecurityHeaders(w, r)

	// Si DOMAIN est configuré, interdit tout accès par un autre nom ou IP directe
	// (sauf /api/v1/health utilisé par le healthcheck Docker sur 127.0.0.1).
	if !s.allowedHost(r) {
		isAPIOrDAV := strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/dav" || strings.HasPrefix(r.URL.Path, "/dav/")
		if !isAPIOrDAV && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			target := "https://" + s.cfg.Domain + r.URL.RequestURI()
			http.Redirect(w, r, target, http.StatusPermanentRedirect)
			return
		}
		writeJSON(w, http.StatusMisdirectedRequest, map[string]string{"error": "hôte non autorisé"})
		return
	}

	// Protection CSRF sur toute méthode mutatrice (WebDAV n'utilise jamais de cookie de session)
	isDAV := r.URL.Path == "/dav" || strings.HasPrefix(r.URL.Path, "/dav/")
	if !isDAV && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		if !s.sameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origine refusée"})
			return
		}
	}

	sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
	s.mux.ServeHTTP(sw, r)

	if r.URL.Path != "/api/v1/health" {
		s.log.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.code,
			"ip", s.clientIP(r),
			"ms", time.Since(start).Milliseconds(),
		)
	}
}

func (s *Server) setSecurityHeaders(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if s.isHTTPS(r) {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		https := s.isHTTPS(r)
		tok := s.auth.ReadToken(r, https)
		if tok == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentification requise"})
			return
		}
		touch := r.URL.Query().Get("passive") != "1"
		u, hash, err := s.auth.ValidateSession(r.Context(), tok, touch)
		if err != nil {
			s.auth.ClearSessionCookie(w, https)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "session expirée"})
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey, u)
		ctx = context.WithValue(ctx, ctxTokenHashKey, hash)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r).Role != "admin" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "droits administrateur requis"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func currentUser(r *http.Request) db.User {
	u, _ := r.Context().Value(ctxUserKey).(db.User)
	return u
}

func currentSessionHash(r *http.Request) string {
	h, _ := r.Context().Value(ctxTokenHashKey).(string)
	return h
}

func (s *Server) fromTrustedProxy(r *http.Request) bool {
	if s.cfg.TrustProxyAll {
		return true
	}
	if len(s.cfg.TrustedProxies) == 0 {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(strings.TrimPrefix(host, "::ffff:"))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range s.cfg.TrustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Server) isTrustedIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, p := range s.cfg.TrustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Server) clientIP(r *http.Request) string {
	direct, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		direct = r.RemoteAddr
	}
	direct = strings.TrimPrefix(direct, "::ffff:")
	if !s.fromTrustedProxy(r) {
		return direct
	}
	xff := r.Header.Get("X-Forwarded-For")
	parts := strings.Split(xff, ",")
	var fallback string
	for i := len(parts) - 1; i >= 0; i-- {
		cand := strings.TrimPrefix(strings.TrimSpace(parts[i]), "::ffff:")
		addr, err := netip.ParseAddr(cand)
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		fallback = addr.String()
		if !s.isTrustedIP(addr) {
			return addr.String()
		}
	}
	if fallback != "" {
		return fallback
	}
	return direct
}

func (s *Server) isHTTPS(r *http.Request) bool {
	if s.cfg.Domain != "" || r.TLS != nil {
		return true
	}
	if s.fromTrustedProxy(r) {
		proto := strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]
		return strings.EqualFold(strings.TrimSpace(proto), "https")
	}
	return false
}

func (s *Server) allowedHost(r *http.Request) bool {
	if s.cfg.Domain == "" || r.URL.Path == "/api/v1/health" {
		return true
	}
	reqHost := strings.ToLower(strings.TrimSpace(r.Host))
	if !strings.Contains(s.cfg.Domain, ":") {
		reqHost = strings.TrimSuffix(reqHost, ":443")
		reqHost = strings.TrimSuffix(reqHost, ":80")
	}
	return reqHost == s.cfg.Domain
}

func (s *Server) sameOrigin(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" {
			return false
		}
		reqHost := strings.ToLower(r.Host)
		if u.Scheme == "https" {
			reqHost = strings.TrimSuffix(reqHost, ":443")
		} else if u.Scheme == "http" {
			reqHost = strings.TrimSuffix(reqHost, ":80")
		}
		if strings.ToLower(u.Host) != reqHost {
			return false
		}
		if s.cfg.Domain != "" && u.Scheme != "https" {
			return false
		}
		return true
	}
	site := r.Header.Get("Sec-Fetch-Site")
	return site == "" || site == "same-origin" || site == "none"
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return readJSONLimit(w, r, dst, 64*1024)
}

func readJSONLimit(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		return errors.New("Content-Type application/json requis")
	}
	// Anti slow-body DoS sur toutes les routes JSON (sans affecter les uploads multipart)
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(15 * time.Second))
	defer func() { _ = rc.SetReadDeadline(time.Time{}) }()

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
