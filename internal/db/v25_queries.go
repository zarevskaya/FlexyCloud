package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

/* ---------- Administration utilisateurs & 2FA ---------- */

func (r *SQLiteRepo) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n)
	return n, err
}

func (r *SQLiteRepo) ListUsersAdmin(ctx context.Context) ([]AdminUserSummary, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT u.id, u.username, u.role, u.quota_bytes, u.totp_enabled, u.created_at,
		        COALESCE((SELECT SUM(f.size) FROM files f WHERE f.user_id = u.id), 0) AS used_bytes
		 FROM users u
		 ORDER BY u.created_at ASC, u.username COLLATE NOCASE ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AdminUserSummary{}
	for rows.Next() {
		var u AdminUserSummary
		var quota sql.NullInt64
		var totpOn int
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &quota, &totpOn, &u.CreatedAt, &u.UsedBytes); err != nil {
			return nil, err
		}
		if quota.Valid {
			u.QuotaBytes = &quota.Int64
		}
		u.TOTPEnabled = totpOn != 0
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) UpdateUserAdmin(ctx context.Context, userID, role string, quotaBytes *int64, newPasswordHash *string) (User, error) {
	if newPasswordHash != nil {
		res, err := r.db.ExecContext(ctx,
			`UPDATE users SET role = ?, quota_bytes = ?, password_hash = ? WHERE id = ?`,
			role, quotaBytes, *newPasswordHash, userID,
		)
		if err != nil {
			return User{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return User{}, ErrNotFound
		}
	} else {
		res, err := r.db.ExecContext(ctx,
			`UPDATE users SET role = ?, quota_bytes = ? WHERE id = ?`,
			role, quotaBytes, userID,
		)
		if err != nil {
			return User{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return User{}, ErrNotFound
		}
	}
	return r.GetUserByID(ctx, userID)
}

func (r *SQLiteRepo) DeleteUserAndCollectKeys(ctx context.Context, userID string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var wpKey sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT wallpaper_key FROM users WHERE id = ?`, userID).Scan(&wpKey); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT storage_key FROM files WHERE user_id = ?
		 UNION
		 SELECT storage_key FROM file_versions WHERE user_id = ?`,
		userID, userID,
	)
	if err != nil {
		return nil, err
	}
	var keys []string
	if wpKey.Valid && wpKey.String != "" {
		keys = append(keys, wpKey.String)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return nil, err
		}
		keys = append(keys, k)
	}
	rows.Close()

	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *SQLiteRepo) SetUserTOTPPending(ctx context.Context, userID, secret string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET totp_secret = ?, totp_enabled = 0, totp_recovery_hashes = NULL WHERE id = ?`,
		secret, userID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) EnableUserTOTP(ctx context.Context, userID, recoveryHashesJSON string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET totp_enabled = 1, totp_recovery_hashes = ? WHERE id = ? AND totp_secret IS NOT NULL`,
		recoveryHashesJSON, userID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) UpdateUserTOTPRecovery(ctx context.Context, userID, recoveryHashesJSON string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET totp_recovery_hashes = ? WHERE id = ?`,
		recoveryHashesJSON, userID,
	)
	return err
}

func (r *SQLiteRepo) DisableUserTOTP(ctx context.Context, userID string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET totp_enabled = 0, totp_secret = NULL, totp_recovery_hashes = NULL WHERE id = ?`,
		userID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

/* ---------- Sessions actives ---------- */

func (r *SQLiteRepo) ListUserSessions(ctx context.Context, userID string, now int64) ([]Session, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT token_hash, user_id, expires_at, last_seen_at, ip, user_agent, created_at
		 FROM sessions
		 WHERE user_id = ? AND expires_at > ?
		 ORDER BY last_seen_at DESC`,
		userID, now,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Session{}
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.TokenHash, &s.UserID, &s.ExpiresAt, &s.LastSeenAt, &s.IP, &s.UserAgent, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) DeleteUserSessionByHash(ctx context.Context, userID, tokenHash string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = ? AND token_hash = ?`,
		userID, tokenHash,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

/* ---------- Partages publics ---------- */

func (r *SQLiteRepo) CreateShare(ctx context.Context, s Share) error {
	if s.CreatedAt == 0 {
		s.CreatedAt = time.Now().Unix()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO shares (id, token, user_id, file_id, folder_id, password_hash, expires_at, max_downloads, downloads, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		s.ID, s.Token, s.UserID, s.FileID, s.FolderID, s.PasswordHash, s.ExpiresAt, s.MaxDownloads, s.CreatedAt,
	)
	if isUniqueErr(err) {
		return ErrConflict
	}
	return err
}

func (r *SQLiteRepo) ListUserShares(ctx context.Context, userID string) ([]Share, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT s.id, s.token, s.user_id, s.file_id, s.folder_id, s.password_hash,
		        s.expires_at, s.max_downloads, s.downloads, s.created_at,
		        COALESCE(fi.name, fo.name, ''),
		        COALESCE(fi.size, 0)
		 FROM shares s
		 LEFT JOIN files fi ON fi.id = s.file_id AND fi.deleted_at IS NULL
		 LEFT JOIN folders fo ON fo.id = s.folder_id AND fo.deleted_at IS NULL
		 WHERE s.user_id = ?
		   AND (fi.id IS NOT NULL OR fo.id IS NOT NULL)
		 ORDER BY s.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Share{}
	for rows.Next() {
		var s Share
		var fileID, folderID, pwHash sql.NullString
		var exp sql.NullInt64
		var maxDL sql.NullInt64
		if err := rows.Scan(
			&s.ID, &s.Token, &s.UserID, &fileID, &folderID, &pwHash,
			&exp, &maxDL, &s.Downloads, &s.CreatedAt,
			&s.ItemName, &s.ItemSize,
		); err != nil {
			return nil, err
		}
		if fileID.Valid {
			s.FileID = &fileID.String
			s.Kind = "file"
		}
		if folderID.Valid {
			s.FolderID = &folderID.String
			s.Kind = "folder"
		}
		if pwHash.Valid && pwHash.String != "" {
			s.PasswordHash = &pwHash.String
			s.HasPassword = true
		}
		if exp.Valid {
			s.ExpiresAt = &exp.Int64
		}
		if maxDL.Valid {
			v := int(maxDL.Int64)
			s.MaxDownloads = &v
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) GetShareByToken(ctx context.Context, token string) (Share, error) {
	var s Share
	var fileID, folderID, pwHash sql.NullString
	var exp, maxDL sql.NullInt64
	err := r.db.QueryRowContext(ctx,
		`SELECT id, token, user_id, file_id, folder_id, password_hash, expires_at, max_downloads, downloads, created_at
		 FROM shares WHERE token = ?`,
		token,
	).Scan(&s.ID, &s.Token, &s.UserID, &fileID, &folderID, &pwHash, &exp, &maxDL, &s.Downloads, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Share{}, ErrNotFound
	}
	if err != nil {
		return Share{}, err
	}
	if fileID.Valid {
		s.FileID = &fileID.String
		s.Kind = "file"
	}
	if folderID.Valid {
		s.FolderID = &folderID.String
		s.Kind = "folder"
	}
	if pwHash.Valid && pwHash.String != "" {
		s.PasswordHash = &pwHash.String
		s.HasPassword = true
	}
	if exp.Valid {
		s.ExpiresAt = &exp.Int64
	}
	if maxDL.Valid {
		v := int(maxDL.Int64)
		s.MaxDownloads = &v
	}
	return s, nil
}

func (r *SQLiteRepo) DeleteShare(ctx context.Context, userID, shareID string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM shares WHERE id = ? AND user_id = ?`, shareID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// IncrementShareDownloads incrémente atomiquement le compteur de téléchargements tant que la limite n'est pas atteinte.
func (r *SQLiteRepo) IncrementShareDownloads(ctx context.Context, shareID string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE shares SET downloads = downloads + 1
		 WHERE id = ? AND (max_downloads IS NULL OR downloads < max_downloads)`,
		shareID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrConflict
	}
	return nil
}

// GetFileInFolderSubtree vérifie strictement qu'un fichier appartient au sous-arbre d'un dossier partagé (anti-IDOR).
func (r *SQLiteRepo) GetFileInFolderSubtree(ctx context.Context, userID, rootFolderID, fileID string) (FileRecord, error) {
	var f FileRecord
	var folder sql.NullString
	err := r.db.QueryRowContext(ctx,
		`WITH RECURSIVE sub(id, depth) AS (
			SELECT id, 0 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT c.id, s.depth + 1 FROM folders c JOIN sub s ON c.parent_id = s.id
			WHERE c.user_id = ? AND c.deleted_at IS NULL AND s.depth < 64
		)
		SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		FROM files
		WHERE id = ? AND user_id = ? AND deleted_at IS NULL AND folder_id IN (SELECT id FROM sub)`,
		rootFolderID, userID, userID, fileID, userID,
	).Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRecord{}, ErrNotFound
	}
	if folder.Valid {
		f.FolderID = &folder.String
	}
	return f, err
}

// ListFolderTreeFiles liste tous les fichiers actifs dans un dossier partagé avec leurs chemins relatifs.
func (r *SQLiteRepo) ListFolderTreeFiles(ctx context.Context, userID, rootFolderID string) ([]FileRecord, map[string]string, error) {
	dRows, err := r.db.QueryContext(ctx,
		`WITH RECURSIVE tree(id, relpath, depth) AS (
			SELECT id, '', 0 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT c.id,
			       CASE WHEN t.relpath = '' THEN c.name ELSE t.relpath || '/' || c.name END,
			       t.depth + 1
			FROM folders c JOIN tree t ON c.parent_id = t.id
			WHERE c.user_id = ? AND c.deleted_at IS NULL AND t.depth < 64
		)
		SELECT id, relpath FROM tree`,
		rootFolderID, userID, userID,
	)
	if err != nil {
		return nil, nil, err
	}
	pathByFolder := make(map[string]string)
	for dRows.Next() {
		var id, rel string
		if err := dRows.Scan(&id, &rel); err != nil {
			dRows.Close()
			return nil, nil, err
		}
		pathByFolder[id] = rel
	}
	dRows.Close()
	if err := dRows.Err(); err != nil {
		return nil, nil, err
	}
	if _, ok := pathByFolder[rootFolderID]; !ok {
		return nil, nil, ErrNotFound
	}

	fRows, err := r.db.QueryContext(ctx,
		`WITH RECURSIVE sub(id, depth) AS (
			SELECT id, 0 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT c.id, s.depth + 1 FROM folders c JOIN sub s ON c.parent_id = s.id
			WHERE c.user_id = ? AND c.deleted_at IS NULL AND s.depth < 64
		)
		SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		FROM files
		WHERE user_id = ? AND deleted_at IS NULL AND folder_id IN (SELECT id FROM sub)
		ORDER BY name COLLATE NOCASE ASC`,
		rootFolderID, userID, userID, userID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer fRows.Close()

	files := []FileRecord{}
	relByFile := make(map[string]string)
	for fRows.Next() {
		var f FileRecord
		var fid sql.NullString
		if err := fRows.Scan(&f.ID, &f.UserID, &fid, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &f.CreatedAt); err != nil {
			return nil, nil, err
		}
		if fid.Valid {
			f.FolderID = &fid.String
			relByFile[f.ID] = pathByFolder[fid.String]
		}
		files = append(files, f)
	}
	return files, relByFile, fRows.Err()
}
