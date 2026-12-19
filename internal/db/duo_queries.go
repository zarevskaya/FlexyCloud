package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

/* ---------- Mots de passe d'application (WebDAV & clients tiers) ---------- */

func (r *SQLiteRepo) CreateAppPassword(ctx context.Context, p AppPassword) error {
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().Unix()
	}
	if p.Scope == "" {
		p.Scope = "webdav"
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO app_passwords (id, user_id, name, prefix, secret_hash, scope, created_at, last_used_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.UserID, p.Name, p.Prefix, p.SecretHash, p.Scope, p.CreatedAt, p.LastUsedAt,
	)
	return err
}

func (r *SQLiteRepo) ListUserAppPasswords(ctx context.Context, userID string) ([]AppPassword, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, name, prefix, secret_hash, scope, created_at, last_used_at
		 FROM app_passwords
		 WHERE user_id = ?
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AppPassword{}
	for rows.Next() {
		var p AppPassword
		var lastUsed sql.NullInt64
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Prefix, &p.SecretHash, &p.Scope, &p.CreatedAt, &lastUsed); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			v := lastUsed.Int64
			p.LastUsedAt = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) TouchAppPassword(ctx context.Context, id string, now int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE app_passwords SET last_used_at = ? WHERE id = ?`,
		now, id,
	)
	return err
}

func (r *SQLiteRepo) DeleteAppPassword(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM app_passwords WHERE id = ? AND user_id = ?`,
		id, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

/* ---------- Favoris (étoiles) ---------- */

func (r *SQLiteRepo) SetFolderStarred(ctx context.Context, userID, folderID string, starred bool) error {
	v := 0
	if starred {
		v = 1
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE folders SET is_starred = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		v, folderID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) SetFileStarred(ctx context.Context, userID, fileID string, starred bool) error {
	v := 0
	if starred {
		v = 1
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE files SET is_starred = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		v, fileID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) ListStarred(ctx context.Context, userID string) (SearchResult, error) {
	out := SearchResult{
		Folders: []Folder{},
		Files:   []FileRecord{},
	}

	dRows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, parent_id, name, color, is_starred, created_at
		 FROM folders
		 WHERE user_id = ? AND deleted_at IS NULL AND is_starred = 1
		 ORDER BY name COLLATE NOCASE ASC`,
		userID,
	)
	if err != nil {
		return SearchResult{}, err
	}
	for dRows.Next() {
		var f Folder
		var parent, col sql.NullString
		var starred int
		if err := dRows.Scan(&f.ID, &f.UserID, &parent, &f.Name, &col, &starred, &f.CreatedAt); err != nil {
			dRows.Close()
			return SearchResult{}, err
		}
		if parent.Valid {
			f.ParentID = &parent.String
		}
		if col.Valid && col.String != "" {
			f.Color = &col.String
		}
		f.Starred = starred == 1
		out.Folders = append(out.Folders, f)
	}
	dRows.Close()
	if err := dRows.Err(); err != nil {
		return SearchResult{}, err
	}

	fRows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
		 FROM files
		 WHERE user_id = ? AND deleted_at IS NULL AND is_starred = 1
		 ORDER BY name COLLATE NOCASE ASC`,
		userID,
	)
	if err != nil {
		return SearchResult{}, err
	}
	for fRows.Next() {
		var f FileRecord
		var folder sql.NullString
		var starred int
		if err := fRows.Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &starred, &f.CreatedAt); err != nil {
			fRows.Close()
			return SearchResult{}, err
		}
		if folder.Valid {
			f.FolderID = &folder.String
		}
		f.Starred = starred == 1
		out.Files = append(out.Files, f)
	}
	fRows.Close()
	if err := fRows.Err(); err != nil {
		return SearchResult{}, err
	}
	return out, nil
}

func (r *SQLiteRepo) StarredCount(ctx context.Context, userID string) (int, error) {
	var df, ff int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM folders WHERE user_id = ? AND deleted_at IS NULL AND is_starred = 1`, userID,
	).Scan(&df); err != nil {
		return 0, err
	}
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM files WHERE user_id = ? AND deleted_at IS NULL AND is_starred = 1`, userID,
	).Scan(&ff); err != nil {
		return 0, err
	}
	return df + ff, nil
}

/* ---------- Résolution par nom (WebDAV) ---------- */

func (r *SQLiteRepo) FindFolderByName(ctx context.Context, userID string, parentID *string, name string) (Folder, error) {
	var row *sql.Row
	if parentID == nil {
		row = r.db.QueryRowContext(ctx,
			`SELECT id, user_id, parent_id, name, color, is_starred, created_at
			 FROM folders WHERE user_id = ? AND parent_id IS NULL AND name = ? AND deleted_at IS NULL`,
			userID, name,
		)
	} else {
		row = r.db.QueryRowContext(ctx,
			`SELECT id, user_id, parent_id, name, color, is_starred, created_at
			 FROM folders WHERE user_id = ? AND parent_id = ? AND name = ? AND deleted_at IS NULL`,
			userID, *parentID, name,
		)
	}
	var f Folder
	var parent, col sql.NullString
	var starred int
	if err := row.Scan(&f.ID, &f.UserID, &parent, &f.Name, &col, &starred, &f.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Folder{}, ErrNotFound
		}
		return Folder{}, err
	}
	if parent.Valid {
		f.ParentID = &parent.String
	}
	if col.Valid && col.String != "" {
		f.Color = &col.String
	}
	f.Starred = starred == 1
	return f, nil
}

func (r *SQLiteRepo) FindFileByName(ctx context.Context, userID string, folderID *string, name string) (FileRecord, error) {
	var row *sql.Row
	if folderID == nil {
		row = r.db.QueryRowContext(ctx,
			`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
			 FROM files WHERE user_id = ? AND folder_id IS NULL AND name = ? AND deleted_at IS NULL`,
			userID, name,
		)
	} else {
		row = r.db.QueryRowContext(ctx,
			`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
			 FROM files WHERE user_id = ? AND folder_id = ? AND name = ? AND deleted_at IS NULL`,
			userID, *folderID, name,
		)
	}
	var f FileRecord
	var folder sql.NullString
	var starred int
	if err := row.Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &starred, &f.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FileRecord{}, ErrNotFound
		}
		return FileRecord{}, err
	}
	if folder.Valid {
		f.FolderID = &folder.String
	}
	f.Starred = starred == 1
	return f, nil
}
