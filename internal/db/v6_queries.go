package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

/* ---------- Tags colorés sur fichiers ---------- */

type FileTag struct {
	ID        string `json:"id"`
	UserID    string `json:"-"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	CreatedAt int64  `json:"createdAt"`
}

/* ---------- Historique de versions léger ---------- */

type FileVersion struct {
	ID         string `json:"id"`
	FileID     string `json:"fileId"`
	UserID     string `json:"-"`
	StorageKey string `json:"-"`
	Size       int64  `json:"size"`
	MimeType   string `json:"mimeType"`
	SHA256     string `json:"sha256"`
	CreatedAt  int64  `json:"createdAt"`
}

func (r *SQLiteRepo) ListUserTags(ctx context.Context, userID string) ([]FileTag, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, name, color, created_at
		 FROM file_tags
		 WHERE user_id = ?
		 ORDER BY name COLLATE NOCASE ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileTag{}
	for rows.Next() {
		var t FileTag
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.Color, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) CreateTag(ctx context.Context, t FileTag) error {
	if t.CreatedAt == 0 {
		t.CreatedAt = time.Now().Unix()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO file_tags (id, user_id, name, color, created_at) VALUES (?, ?, ?, ?, ?)`,
		t.ID, t.UserID, t.Name, t.Color, t.CreatedAt,
	)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrConflict
	}
	return err
}

func (r *SQLiteRepo) DeleteTag(ctx context.Context, userID, tagID string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM file_tags WHERE id = ? AND user_id = ?`, tagID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) SetFileTags(ctx context.Context, userID, fileID string, tagIDs []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM files WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, fileID, userID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_tag_links WHERE file_id = ?`, fileID); err != nil {
		return err
	}
	for _, tid := range tagIDs {
		tid = strings.TrimSpace(tid)
		if tid == "" {
			continue
		}
		var ok int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM file_tags WHERE id = ? AND user_id = ?`, tid, userID).Scan(&ok); err != nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO file_tag_links (file_id, tag_id) VALUES (?, ?)`, fileID, tid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *SQLiteRepo) ListUserFileTagLinks(ctx context.Context, userID string) (map[string][]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT l.file_id, l.tag_id
		 FROM file_tag_links l
		 JOIN file_tags t ON t.id = l.tag_id
		 WHERE t.user_id = ?`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]string)
	for rows.Next() {
		var fid, tid string
		if err := rows.Scan(&fid, &tid); err != nil {
			return nil, err
		}
		out[fid] = append(out[fid], tid)
	}
	return out, rows.Err()
}

/* ---------- Versions de fichiers ---------- */

func (r *SQLiteRepo) CreateFileVersion(ctx context.Context, v FileVersion) error {
	if v.CreatedAt == 0 {
		v.CreatedAt = time.Now().Unix()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO file_versions (id, file_id, user_id, storage_key, size, mime_type, sha256, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, v.FileID, v.UserID, v.StorageKey, v.Size, v.MimeType, v.SHA256, v.CreatedAt,
	)
	return err
}

func (r *SQLiteRepo) ListFileVersions(ctx context.Context, userID, fileID string) ([]FileVersion, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, file_id, user_id, storage_key, size, mime_type, sha256, created_at
		 FROM file_versions
		 WHERE file_id = ? AND user_id = ?
		 ORDER BY created_at DESC, id DESC`,
		fileID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileVersion{}
	for rows.Next() {
		var v FileVersion
		if err := rows.Scan(&v.ID, &v.FileID, &v.UserID, &v.StorageKey, &v.Size, &v.MimeType, &v.SHA256, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) GetFileVersion(ctx context.Context, userID, fileID, versionID string) (FileVersion, error) {
	var v FileVersion
	err := r.db.QueryRowContext(ctx,
		`SELECT id, file_id, user_id, storage_key, size, mime_type, sha256, created_at
		 FROM file_versions
		 WHERE id = ? AND file_id = ? AND user_id = ?`,
		versionID, fileID, userID,
	).Scan(&v.ID, &v.FileID, &v.UserID, &v.StorageKey, &v.Size, &v.MimeType, &v.SHA256, &v.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FileVersion{}, ErrNotFound
	}
	return v, err
}

func (r *SQLiteRepo) DeleteFileVersion(ctx context.Context, userID, fileID, versionID string) (string, error) {
	var key string
	err := r.db.QueryRowContext(ctx,
		`SELECT storage_key FROM file_versions WHERE id = ? AND file_id = ? AND user_id = ?`,
		versionID, fileID, userID,
	).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err := r.db.ExecContext(ctx, `DELETE FROM file_versions WHERE id = ? AND user_id = ?`, versionID, userID); err != nil {
		return "", err
	}
	return key, nil
}

// PruneFileVersions conserve les keepMax versions les plus récentes d'un fichier
// et renvoie les clés de stockage des versions supprimées pour effacement sur disque.
func (r *SQLiteRepo) PruneFileVersions(ctx context.Context, fileID string, keepMax int) ([]string, error) {
	if keepMax < 1 {
		keepMax = 10
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx,
		`SELECT id, storage_key FROM file_versions
		 WHERE file_id = ?
		 ORDER BY created_at DESC, id DESC
		 LIMIT -1 OFFSET ?`,
		fileID, keepMax,
	)
	if err != nil {
		return nil, err
	}
	var ids []string
	var keys []string
	for rows.Next() {
		var id, k string
		if err := rows.Scan(&id, &k); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM file_versions WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}
