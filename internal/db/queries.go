package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("ressource introuvable")
	ErrConflict = errors.New("un élément du même nom existe déjà")
	ErrCycle    = errors.New("impossible de déplacer un dossier dans lui-même ou un de ses sous-dossiers")
)

type User struct {
	ID                 string  `json:"id"`
	Username           string  `json:"username"`
	PasswordHash       string  `json:"-"`
	AuthProvider       string  `json:"authProvider"`
	ExternalSubject    *string `json:"-"`
	Role               string  `json:"role"`
	QuotaBytes         *int64  `json:"quotaBytes"`
	CreatedAt          int64   `json:"createdAt"`
	TOTPSecret         *string `json:"-"`
	TOTPEnabled        bool    `json:"totpEnabled"`
	TOTPRecoveryHashes *string `json:"-"`
	Preferences        string  `json:"-"`
	WallpaperKey       *string `json:"-"`
}

type AdminUserSummary struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	QuotaBytes  *int64 `json:"quotaBytes"`
	UsedBytes   int64  `json:"usedBytes"`
	TOTPEnabled bool   `json:"totpEnabled"`
	CreatedAt   int64  `json:"createdAt"`
}

type Share struct {
	ID           string  `json:"id"`
	Token        string  `json:"token"`
	UserID       string  `json:"-"`
	FileID       *string `json:"fileId,omitempty"`
	FolderID     *string `json:"folderId,omitempty"`
	PasswordHash *string `json:"-"`
	HasPassword  bool    `json:"hasPassword"`
	ExpiresAt    *int64  `json:"expiresAt"`
	MaxDownloads *int    `json:"maxDownloads"`
	Downloads    int     `json:"downloads"`
	CreatedAt    int64   `json:"createdAt"`
	// Champs enrichis pour la vue propriétaire
	Kind     string `json:"kind,omitempty"`
	ItemName string `json:"itemName,omitempty"`
	ItemSize int64  `json:"itemSize,omitempty"`
}

type AuditEntry struct {
	ID        int64   `json:"id"`
	UserID    *string `json:"userId,omitempty"`
	Username  string  `json:"username"`
	Action    string  `json:"action"`
	Target    string  `json:"target"`
	IP        string  `json:"ip"`
	OK        bool    `json:"ok"`
	CreatedAt int64   `json:"createdAt"`
}

type Session struct {
	TokenHash  string
	UserID     string
	ExpiresAt  int64
	LastSeenAt int64
	IP         string
	UserAgent  string
	CreatedAt  int64
}

type AppPassword struct {
	ID         string `json:"id"`
	UserID     string `json:"-"`
	Name       string `json:"name"`
	Prefix     string `json:"prefix"`
	SecretHash string `json:"-"`
	Scope      string `json:"scope"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt *int64 `json:"lastUsedAt"`
}

type S3Mount struct {
	ID             string  `json:"id"`
	OwnerID        string  `json:"ownerId"`
	Name           string  `json:"name"`
	Endpoint       string  `json:"endpoint"`
	Bucket         string  `json:"bucket"`
	Region         string  `json:"region"`
	Prefix         string  `json:"prefix"`
	AccessKey      string  `json:"accessKey"`
	SecretKeyEnc   string  `json:"-"`
	PathStyle      bool    `json:"pathStyle"`
	SkipTLSVerify  bool    `json:"skipTlsVerify"`
	ReadOnly       bool    `json:"readOnly"`
	Enabled        bool    `json:"enabled"`
	Visibility     string  `json:"visibility"` // "private" | "all" | "user"
	TargetUserID   *string `json:"targetUserId,omitempty"`
	TargetUsername string  `json:"targetUsername,omitempty"`
	CreatedAt      int64   `json:"createdAt"`
}

type SFTPMount struct {
	ID              string  `json:"id"`
	OwnerID         string  `json:"ownerId"`
	Name            string  `json:"name"`
	Host            string  `json:"host"`
	Port            int     `json:"port"`
	Username        string  `json:"username"`
	BasePath        string  `json:"basePath"`
	AuthType        string  `json:"authType"` // "key" | "password"
	SecretEnc       string  `json:"-"`
	PassphraseEnc   string  `json:"-"`
	HasPassphrase   bool    `json:"hasPassphrase"`
	HostFingerprint string  `json:"hostFingerprint"`
	ReadOnly        bool    `json:"readOnly"`
	Enabled         bool    `json:"enabled"`
	Visibility      string  `json:"visibility"` // "private" | "all" | "user"
	TargetUserID    *string `json:"targetUserId,omitempty"`
	TargetUsername  string  `json:"targetUsername,omitempty"`
	CreatedAt       int64   `json:"createdAt"`
}

type WebDAVMount struct {
	ID             string  `json:"id"`
	OwnerID        string  `json:"ownerId"`
	Name           string  `json:"name"`
	Endpoint       string  `json:"endpoint"`
	BasePath       string  `json:"basePath"`
	Username       string  `json:"username"`
	PasswordEnc    string  `json:"-"`
	HasPassword    bool    `json:"hasPassword"`
	SkipTLSVerify  bool    `json:"skipTlsVerify"`
	ReadOnly       bool    `json:"readOnly"`
	Enabled        bool    `json:"enabled"`
	Visibility     string  `json:"visibility"` // "private" | "all" | "user"
	TargetUserID   *string `json:"targetUserId,omitempty"`
	TargetUsername string  `json:"targetUsername,omitempty"`
	CreatedAt      int64   `json:"createdAt"`
}

type Folder struct {
	ID        string  `json:"id"`
	UserID    string  `json:"-"`
	ParentID  *string `json:"parentId"`
	Name      string  `json:"name"`
	Color     *string `json:"color,omitempty"`
	Starred   bool    `json:"starred"`
	CreatedAt int64   `json:"createdAt"`
	DeletedAt *int64  `json:"deletedAt,omitempty"`
}

type FileRecord struct {
	ID         string  `json:"id"`
	UserID     string  `json:"-"`
	FolderID   *string `json:"folderId"`
	StorageKey string  `json:"-"`
	Name       string  `json:"name"`
	Size       int64   `json:"size"`
	MimeType   string  `json:"mimeType"`
	SHA256     string  `json:"sha256"`
	Starred    bool    `json:"starred"`
	CreatedAt  int64   `json:"createdAt"`
	DeletedAt  *int64  `json:"deletedAt,omitempty"`
}

type ArchiveEntry struct {
	RelPath    string
	IsDir      bool
	StorageKey string
	Size       int64
	MimeType   string
	CreatedAt  int64
}

type TrashList struct {
	Folders    []Folder     `json:"folders"`
	Files      []FileRecord `json:"files"`
	TotalBytes int64        `json:"totalBytes"`
	Count      int          `json:"count"`
}

type SearchResult struct {
	Folders []Folder     `json:"folders"`
	Files   []FileRecord `json:"files"`
}

// Repository isole toute la persistance pour permettre des tests propres et une migration future éventuelle (ex. PostgreSQL).
type Repository interface {
	Ping(ctx context.Context) error
	Close() error

	CountUsers(ctx context.Context) (int, error)
	CountAdmins(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, u User) error
	GetUserByUsername(ctx context.Context, username string) (User, error)
	GetUserByID(ctx context.Context, id string) (User, error)
	GetUserByExternalSubject(ctx context.Context, authProvider, externalSubject string) (User, error)
	ListUsersAdmin(ctx context.Context) ([]AdminUserSummary, error)
	UpdateUserPassword(ctx context.Context, userID, passwordHash string) error
	UpdateUserAdmin(ctx context.Context, userID, role string, quotaBytes *int64, newPasswordHash *string) (User, error)
	DeleteUserAndCollectKeys(ctx context.Context, userID string) ([]string, error)
	SetUserTOTPPending(ctx context.Context, userID, secret string) error
	EnableUserTOTP(ctx context.Context, userID, recoveryHashesJSON string) error
	UpdateUserTOTPRecovery(ctx context.Context, userID, recoveryHashesJSON string) error
	DisableUserTOTP(ctx context.Context, userID string) error
	UpdateUserPreferences(ctx context.Context, userID, prefsJSON string) error
	SetUserWallpaper(ctx context.Context, userID string, wallpaperKey *string) (oldKey *string, err error)
	UserUsedBytes(ctx context.Context, userID string) (int64, error)

	GetAppSettings(ctx context.Context) (map[string]string, error)
	SetAppSetting(ctx context.Context, key, value string) error

	CreateSession(ctx context.Context, s Session) error
	GetSession(ctx context.Context, tokenHash string) (Session, error)
	ListUserSessions(ctx context.Context, userID string, now int64) ([]Session, error)
	TouchSession(ctx context.Context, tokenHash string, now int64) error
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteUserSessionByHash(ctx context.Context, userID, tokenHash string) error
	DeleteUserSessions(ctx context.Context, userID string, exceptHash string) error
	PruneExpiredSessions(ctx context.Context, now int64, idleCutoff int64) error

	CreateFolder(ctx context.Context, f Folder) error
	EnsureFolderPath(ctx context.Context, userID string, parentID *string, segments []string) (Folder, error)
	GetFolder(ctx context.Context, userID, folderID string) (Folder, error)
	ListFolders(ctx context.Context, userID string, parentID *string) ([]Folder, error)
	ListAllFolders(ctx context.Context, userID string) ([]Folder, error)
	FolderBreadcrumbs(ctx context.Context, userID, folderID string) ([]Folder, error)
	UpdateFolder(ctx context.Context, userID, folderID, newName string, newParentID *string, newColor *string) (Folder, error)
	TrashFolderTree(ctx context.Context, userID, folderID string) (int, error)
	DeleteFolderTree(ctx context.Context, userID, folderID string) ([]string, error)
	FolderArchiveEntries(ctx context.Context, userID, folderID string) (Folder, []ArchiveEntry, error)

	CreateFile(ctx context.Context, f FileRecord) error
	GetFile(ctx context.Context, userID, fileID string) (FileRecord, error)
	ListFiles(ctx context.Context, userID string, folderID *string) ([]FileRecord, error)
	UpdateFile(ctx context.Context, userID, fileID, newName string, newFolderID *string) (FileRecord, error)
	UpdateFileContent(ctx context.Context, userID, fileID, newStorageKey string, newSize int64, newSHA256 string) (oldStorageKey string, updated FileRecord, err error)
	TrashFile(ctx context.Context, userID, fileID string) error
	DeleteFile(ctx context.Context, userID, fileID string) (FileRecord, error)

	ListTrash(ctx context.Context, userID string) (TrashList, error)
	TrashCount(ctx context.Context, userID string) (int, error)
	RestoreFile(ctx context.Context, userID, fileID string) (FileRecord, error)
	RestoreFolderTree(ctx context.Context, userID, folderID string) (Folder, error)
	PurgeFile(ctx context.Context, userID, fileID string) ([]string, error)
	PurgeFolderTree(ctx context.Context, userID, folderID string) ([]string, error)
	EmptyTrash(ctx context.Context, userID string) ([]string, error)
	PurgeExpiredTrash(ctx context.Context, cutoffUnix int64) ([]string, error)
	PurgeExpiredTrashForUser(ctx context.Context, userID string, cutoffUnix int64) ([]string, error)
	ListAllActiveFiles(ctx context.Context) ([]FileRecord, error)
	ListUserActiveFiles(ctx context.Context, userID string) ([]FileRecord, error)
	ListUserMediaFiles(ctx context.Context, userID, kind string) ([]FileRecord, error)
	ListUserTags(ctx context.Context, userID string) ([]FileTag, error)
	CreateTag(ctx context.Context, t FileTag) error
	DeleteTag(ctx context.Context, userID, tagID string) error
	SetFileTags(ctx context.Context, userID, fileID string, tagIDs []string) error
	ListUserFileTagLinks(ctx context.Context, userID string) (map[string][]string, error)
	CreateFileVersion(ctx context.Context, v FileVersion) error
	ListFileVersions(ctx context.Context, userID, fileID string) ([]FileVersion, error)
	GetFileVersion(ctx context.Context, userID, fileID, versionID string) (FileVersion, error)
	DeleteFileVersion(ctx context.Context, userID, fileID, versionID string) (string, error)
	PruneFileVersions(ctx context.Context, fileID string, keepMax int) ([]string, error)

	RecordAudit(ctx context.Context, entry AuditEntry) error
	ListUserAudit(ctx context.Context, userID string, limit int) ([]AuditEntry, error)
	ListAllAudit(ctx context.Context, limit int) ([]AuditEntry, error)
	PruneOldAuditLogs(ctx context.Context, cutoffUnix int64) error

	Search(ctx context.Context, userID, query string) (SearchResult, error)

	CreateShare(ctx context.Context, s Share) error
	ListUserShares(ctx context.Context, userID string) ([]Share, error)
	GetShareByToken(ctx context.Context, token string) (Share, error)
	DeleteShare(ctx context.Context, userID, shareID string) error
	IncrementShareDownloads(ctx context.Context, shareID string) error

	CreateDropLink(ctx context.Context, d DropLink) error
	ListUserDropLinks(ctx context.Context, userID string) ([]DropLink, error)
	GetDropLinkByToken(ctx context.Context, token string) (DropLink, error)
	DeleteDropLink(ctx context.Context, userID, id string) error
	RecordDropUpload(ctx context.Context, id string, addedBytes int64) error
	GetFileInFolderSubtree(ctx context.Context, userID, rootFolderID, fileID string) (FileRecord, error)
	ListFolderTreeFiles(ctx context.Context, userID, rootFolderID string) ([]FileRecord, map[string]string, error)

	CreateAppPassword(ctx context.Context, p AppPassword) error
	ListUserAppPasswords(ctx context.Context, userID string) ([]AppPassword, error)
	TouchAppPassword(ctx context.Context, id string, now int64) error
	DeleteAppPassword(ctx context.Context, userID, id string) error

	SetFolderStarred(ctx context.Context, userID, folderID string, starred bool) error
	SetFileStarred(ctx context.Context, userID, fileID string, starred bool) error
	ListStarred(ctx context.Context, userID string) (SearchResult, error)
	StarredCount(ctx context.Context, userID string) (int, error)

	FindFolderByName(ctx context.Context, userID string, parentID *string, name string) (Folder, error)
	FindFileByName(ctx context.Context, userID string, folderID *string, name string) (FileRecord, error)

	CreateS3Mount(ctx context.Context, m S3Mount) error
	GetS3Mount(ctx context.Context, id string) (S3Mount, error)
	ListAllS3Mounts(ctx context.Context) ([]S3Mount, error)
	ListAccessibleS3Mounts(ctx context.Context, userID string, isAdmin bool) ([]S3Mount, error)
	UpdateS3Mount(ctx context.Context, m S3Mount) (S3Mount, error)
	DeleteS3Mount(ctx context.Context, id string) error

	CreateSFTPMount(ctx context.Context, m SFTPMount) error
	GetSFTPMount(ctx context.Context, id string) (SFTPMount, error)
	ListAllSFTPMounts(ctx context.Context) ([]SFTPMount, error)
	ListAccessibleSFTPMounts(ctx context.Context, userID string, isAdmin bool) ([]SFTPMount, error)
	UpdateSFTPMount(ctx context.Context, m SFTPMount) (SFTPMount, error)
	DeleteSFTPMount(ctx context.Context, id string) error

	CreateWebDAVMount(ctx context.Context, m WebDAVMount) error
	GetWebDAVMount(ctx context.Context, id string) (WebDAVMount, error)
	ListAllWebDAVMounts(ctx context.Context) ([]WebDAVMount, error)
	ListAccessibleWebDAVMounts(ctx context.Context, userID string, isAdmin bool) ([]WebDAVMount, error)
	UpdateWebDAVMount(ctx context.Context, m WebDAVMount) (WebDAVMount, error)
	DeleteWebDAVMount(ctx context.Context, id string) error

	GetUserDashboardStats(ctx context.Context, userID string, now int64) (UserDashboardStats, error)
	ListRecentFiles(ctx context.Context, userID string, limit int) ([]FileRecord, error)
	GetAdminGlobalStats(ctx context.Context, now int64) (AdminGlobalStats, error)
	BackupTo(ctx context.Context, destPath string) error

	CreateSyncJob(ctx context.Context, j SyncJob) error
	GetSyncJob(ctx context.Context, id string) (SyncJob, error)
	ListSyncJobsByUser(ctx context.Context, userID string) ([]SyncJob, error)
	ListEnabledSyncJobs(ctx context.Context) ([]SyncJob, error)
	UpdateSyncJob(ctx context.Context, j SyncJob) error
	UpdateSyncJobStatus(ctx context.Context, id, status, errMsg, summary string, runAt *int64) error
	DeleteSyncJob(ctx context.Context, userID, id string) error
	ListSyncState(ctx context.Context, jobID string) ([]SyncStateEntry, error)
	UpsertSyncState(ctx context.Context, e SyncStateEntry) error
	DeleteSyncState(ctx context.Context, jobID, relPath string) error
	ResetSyncState(ctx context.Context, jobID string) error
	CreateSyncRun(ctx context.Context, run SyncRun) error
	FinishSyncRun(ctx context.Context, run SyncRun) error
	ListSyncRuns(ctx context.Context, jobID string, limit int) ([]SyncRun, error)

	ListUserDirectory(ctx context.Context, excludeUserID string) ([]DirectoryUser, error)
	CreateUserShare(ctx context.Context, s UserShare) (UserShare, error)
	UpdateUserSharePermission(ctx context.Context, ownerID, shareID, permission string) error
	DeleteUserShare(ctx context.Context, ownerID, shareID string) error
	ListUserSharesSent(ctx context.Context, ownerID string) ([]UserShare, error)
	ListUserSharesReceived(ctx context.Context, recipientID string) ([]UserShare, error)
	GetUserShareForRecipient(ctx context.Context, recipientID, shareID string) (UserShare, error)

	CreatePasskey(ctx context.Context, p Passkey) error
	ListUserPasskeys(ctx context.Context, userID string) ([]Passkey, error)
	GetPasskeyByCredentialID(ctx context.Context, credentialID []byte) (Passkey, error)
	CountAllPasskeys(ctx context.Context) (int, error)
	UpdatePasskeyUsage(ctx context.Context, id string, signCount uint32, cloneWarning, backupEligible, backupState bool, now int64) error
	RenamePasskey(ctx context.Context, userID, id, name string) error
	DeletePasskey(ctx context.Context, userID, id string) error
}

type SQLiteRepo struct {
	db  *sql.DB
	rdb *sql.DB
}

func (r *SQLiteRepo) readDB() *sql.DB {
	if r.rdb != nil {
		return r.rdb
	}
	return r.db
}

func (r *SQLiteRepo) Ping(ctx context.Context) error { return r.db.PingContext(ctx) }
func (r *SQLiteRepo) Close() error {
	var rerr error
	if r.rdb != nil {
		rerr = r.rdb.Close()
	}
	werr := r.db.Close()
	if werr != nil {
		return werr
	}
	return rerr
}

func isUniqueErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

/* ---------- Utilisateurs ---------- */

func (r *SQLiteRepo) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (r *SQLiteRepo) CreateUser(ctx context.Context, u User) error {
	if u.AuthProvider == "" {
		u.AuthProvider = "local"
	}
	if u.Role == "" {
		u.Role = "user"
	}
	if u.CreatedAt == 0 {
		u.CreatedAt = time.Now().Unix()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, username, password_hash, auth_provider, external_subject, role, quota_bytes, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Username, u.PasswordHash, u.AuthProvider, u.ExternalSubject, u.Role, u.QuotaBytes, u.CreatedAt,
	)
	if isUniqueErr(err) {
		return ErrConflict
	}
	return err
}

func (r *SQLiteRepo) GetUserByUsername(ctx context.Context, username string) (User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, auth_provider, external_subject, role, quota_bytes, created_at,
		        totp_secret, totp_enabled, totp_recovery_hashes, preferences, wallpaper_key
		 FROM users WHERE username = ?`, username))
}

func (r *SQLiteRepo) GetUserByID(ctx context.Context, id string) (User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, auth_provider, external_subject, role, quota_bytes, created_at,
		        totp_secret, totp_enabled, totp_recovery_hashes, preferences, wallpaper_key
		 FROM users WHERE id = ?`, id))
}

func (r *SQLiteRepo) GetUserByExternalSubject(ctx context.Context, authProvider, externalSubject string) (User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, auth_provider, external_subject, role, quota_bytes, created_at,
		        totp_secret, totp_enabled, totp_recovery_hashes, preferences, wallpaper_key
		 FROM users WHERE auth_provider = ? AND external_subject = ?`, authProvider, externalSubject))
}

func (r *SQLiteRepo) scanUser(row *sql.Row) (User, error) {
	var u User
	var ext, totpSec, totpRec, wpKey sql.NullString
	var quota sql.NullInt64
	var totpOn int
	if err := row.Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.AuthProvider, &ext, &u.Role, &quota, &u.CreatedAt,
		&totpSec, &totpOn, &totpRec, &u.Preferences, &wpKey,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, err
	}
	if ext.Valid {
		u.ExternalSubject = &ext.String
	}
	if quota.Valid {
		u.QuotaBytes = &quota.Int64
	}
	if totpSec.Valid {
		u.TOTPSecret = &totpSec.String
	}
	u.TOTPEnabled = totpOn != 0
	if totpRec.Valid {
		u.TOTPRecoveryHashes = &totpRec.String
	}
	if wpKey.Valid && wpKey.String != "" {
		u.WallpaperKey = &wpKey.String
	}
	return u, nil
}

func (r *SQLiteRepo) UserUsedBytes(ctx context.Context, userID string) (int64, error) {
	var total int64
	err := r.readDB().QueryRowContext(ctx,
		`SELECT (SELECT COALESCE(SUM(size), 0) FROM files WHERE user_id = ?)
		      + (SELECT COALESCE(SUM(size), 0) FROM file_versions WHERE user_id = ?)`,
		userID, userID,
	).Scan(&total)
	return total, err
}

/* ---------- Sessions ---------- */

func (r *SQLiteRepo) CreateSession(ctx context.Context, s Session) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at, last_seen_at, ip, user_agent, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		s.TokenHash, s.UserID, s.ExpiresAt, s.LastSeenAt, s.IP, s.UserAgent, s.CreatedAt,
	)
	return err
}

func (r *SQLiteRepo) GetSession(ctx context.Context, tokenHash string) (Session, error) {
	var s Session
	err := r.readDB().QueryRowContext(ctx,
		`SELECT token_hash, user_id, expires_at, last_seen_at, ip, user_agent, created_at
		 FROM sessions WHERE token_hash = ?`, tokenHash,
	).Scan(&s.TokenHash, &s.UserID, &s.ExpiresAt, &s.LastSeenAt, &s.IP, &s.UserAgent, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	return s, err
}

func (r *SQLiteRepo) TouchSession(ctx context.Context, tokenHash string, now int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, now, tokenHash)
	return err
}

func (r *SQLiteRepo) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (r *SQLiteRepo) DeleteUserSessions(ctx context.Context, userID string, exceptHash string) error {
	if exceptHash == "" {
		_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`, userID, exceptHash)
	return err
}

func (r *SQLiteRepo) PruneExpiredSessions(ctx context.Context, now int64, idleCutoff int64) error {
	if idleCutoff > 0 {
		_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ? OR last_seen_at <= ?`, now, idleCutoff)
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now)
	return err
}

/* ---------- Dossiers ---------- */

func (r *SQLiteRepo) CreateFolder(ctx context.Context, f Folder) error {
	if f.CreatedAt == 0 {
		f.CreatedAt = time.Now().Unix()
	}
	if f.ParentID != nil {
		if _, err := r.GetFolder(ctx, f.UserID, *f.ParentID); err != nil {
			return err
		}
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO folders (id, user_id, parent_id, name, color, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		f.ID, f.UserID, f.ParentID, f.Name, f.Color, f.CreatedAt,
	)
	if isUniqueErr(err) {
		return ErrConflict
	}
	return err
}

func (r *SQLiteRepo) GetFolder(ctx context.Context, userID, folderID string) (Folder, error) {
	var f Folder
	var parent, col sql.NullString
	var starred int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, parent_id, name, color, is_starred, created_at
		 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		folderID, userID,
	).Scan(&f.ID, &f.UserID, &parent, &f.Name, &col, &starred, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Folder{}, ErrNotFound
	}
	if parent.Valid {
		f.ParentID = &parent.String
	}
	if col.Valid && col.String != "" {
		f.Color = &col.String
	}
	f.Starred = starred == 1
	return f, err
}

func (r *SQLiteRepo) ListFolders(ctx context.Context, userID string, parentID *string) ([]Folder, error) {
	var rows *sql.Rows
	var err error
	if parentID == nil {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, user_id, parent_id, name, color, is_starred, created_at
			 FROM folders WHERE user_id = ? AND parent_id IS NULL AND deleted_at IS NULL
			 ORDER BY name COLLATE NOCASE ASC`, userID)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, user_id, parent_id, name, color, is_starred, created_at
			 FROM folders WHERE user_id = ? AND parent_id = ? AND deleted_at IS NULL
			 ORDER BY name COLLATE NOCASE ASC`, userID, *parentID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Folder{}
	for rows.Next() {
		var f Folder
		var parent, col sql.NullString
		var starred int
		if err := rows.Scan(&f.ID, &f.UserID, &parent, &f.Name, &col, &starred, &f.CreatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			f.ParentID = &parent.String
		}
		if col.Valid && col.String != "" {
			f.Color = &col.String
		}
		f.Starred = starred == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) FolderBreadcrumbs(ctx context.Context, userID, folderID string) ([]Folder, error) {
	rows, err := r.db.QueryContext(ctx,
		`WITH RECURSIVE trail(id, user_id, parent_id, name, created_at, depth) AS (
			SELECT id, user_id, parent_id, name, created_at, 0
			FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT f.id, f.user_id, f.parent_id, f.name, f.created_at, t.depth + 1
			FROM folders f JOIN trail t ON f.id = t.parent_id
			WHERE f.user_id = ? AND f.deleted_at IS NULL AND t.depth < 64
		)
		SELECT id, user_id, parent_id, name, created_at FROM trail ORDER BY depth DESC`,
		folderID, userID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Folder{}
	for rows.Next() {
		var f Folder
		var parent sql.NullString
		if err := rows.Scan(&f.ID, &f.UserID, &parent, &f.Name, &f.CreatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			f.ParentID = &parent.String
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	return out, rows.Err()
}

// DeleteFolderTree supprime le dossier et ses descendants (ON DELETE CASCADE) et renvoie les clés de stockage des fichiers à effacer du disque.
func (r *SQLiteRepo) DeleteFolderTree(ctx context.Context, userID, folderID string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, folderID, userID,
	).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	rows, err := tx.QueryContext(ctx,
		`WITH RECURSIVE sub(id) AS (
			SELECT id FROM folders WHERE id = ? AND user_id = ?
			UNION ALL
			SELECT f.id FROM folders f JOIN sub s ON f.parent_id = s.id WHERE f.user_id = ?
		),
		del_files(id, storage_key) AS (
			SELECT id, storage_key FROM files WHERE user_id = ? AND folder_id IN (SELECT id FROM sub)
		)
		SELECT storage_key FROM del_files
		UNION
		SELECT fv.storage_key FROM file_versions fv WHERE fv.file_id IN (SELECT id FROM del_files)`,
		folderID, userID, userID, userID,
	)
	if err != nil {
		return nil, err
	}
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return nil, err
		}
		keys = append(keys, k)
	}
	rows.Close()

	if _, err := tx.ExecContext(ctx, `DELETE FROM folders WHERE id = ? AND user_id = ?`, folderID, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

/* ---------- Fichiers ---------- */

func (r *SQLiteRepo) CreateFile(ctx context.Context, f FileRecord) error {
	if f.CreatedAt == 0 {
		f.CreatedAt = time.Now().Unix()
	}
	if f.FolderID != nil {
		if _, err := r.GetFolder(ctx, f.UserID, *f.FolderID); err != nil {
			return err
		}
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO files (id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.UserID, f.FolderID, f.StorageKey, f.Name, f.Size, f.MimeType, f.SHA256, f.CreatedAt,
	)
	if isUniqueErr(err) {
		return ErrConflict
	}
	return err
}

func (r *SQLiteRepo) GetFile(ctx context.Context, userID, fileID string) (FileRecord, error) {
	var f FileRecord
	var folder sql.NullString
	var starred int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
		 FROM files WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		fileID, userID,
	).Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &starred, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRecord{}, ErrNotFound
	}
	if folder.Valid {
		f.FolderID = &folder.String
	}
	f.Starred = starred == 1
	return f, err
}

func (r *SQLiteRepo) ListFiles(ctx context.Context, userID string, folderID *string) ([]FileRecord, error) {
	var rows *sql.Rows
	var err error
	if folderID == nil {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
			 FROM files WHERE user_id = ? AND folder_id IS NULL AND deleted_at IS NULL
			 ORDER BY name COLLATE NOCASE ASC`, userID)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
			 FROM files WHERE user_id = ? AND folder_id = ? AND deleted_at IS NULL
			 ORDER BY name COLLATE NOCASE ASC`, userID, *folderID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []FileRecord{}
	for rows.Next() {
		var f FileRecord
		var folder sql.NullString
		var starred int
		if err := rows.Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &starred, &f.CreatedAt); err != nil {
			return nil, err
		}
		if folder.Valid {
			f.FolderID = &folder.String
		}
		f.Starred = starred == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) DeleteFile(ctx context.Context, userID, fileID string) (FileRecord, error) {
	f, err := r.GetFile(ctx, userID, fileID)
	if err != nil {
		return FileRecord{}, err
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM files WHERE id = ? AND user_id = ?`, fileID, userID)
	if err != nil {
		return FileRecord{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return FileRecord{}, ErrNotFound
	}
	return f, nil
}
