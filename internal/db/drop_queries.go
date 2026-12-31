package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type DropLink struct {
	ID            string  `json:"id"`
	Token         string  `json:"token"`
	UserID        string  `json:"-"`
	FolderID      *string `json:"folderId"`
	FolderName    string  `json:"folderName"`
	Title         string  `json:"title"`
	PasswordHash  *string `json:"-"`
	HasPassword   bool    `json:"hasPassword"`
	ExpiresAt     *int64  `json:"expiresAt"`
	MaxFiles      *int    `json:"maxFiles"`
	MaxTotalBytes *int64  `json:"maxTotalBytes"`
	MaxFileBytes  *int64  `json:"maxFileBytes"`
	UploadedCount int     `json:"uploadedCount"`
	UploadedBytes int64   `json:"uploadedBytes"`
	CreatedAt     int64   `json:"createdAt"`
}

func (r *SQLiteRepo) CreateDropLink(ctx context.Context, d DropLink) error {
	now := time.Now().Unix()
	if d.CreatedAt == 0 {
		d.CreatedAt = now
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO drop_links (
			id, token, user_id, folder_id, title, password_hash,
			expires_at, max_files, max_total_bytes, max_file_bytes,
			uploaded_count, uploaded_bytes, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)`,
		d.ID, d.Token, d.UserID, d.FolderID, d.Title, d.PasswordHash,
		d.ExpiresAt, d.MaxFiles, d.MaxTotalBytes, d.MaxFileBytes, d.CreatedAt,
	)
	return err
}

func scanDropLink(row interface{ Scan(...any) error }) (DropLink, error) {
	var d DropLink
	var folderID, pwdHash, folderName sql.NullString
	var expiresAt, maxTotal, maxFile sql.NullInt64
	var maxFiles sql.NullInt64
	err := row.Scan(
		&d.ID, &d.Token, &d.UserID, &folderID, &d.Title, &pwdHash,
		&expiresAt, &maxFiles, &maxTotal, &maxFile,
		&d.UploadedCount, &d.UploadedBytes, &d.CreatedAt, &folderName,
	)
	if err != nil {
		return d, err
	}
	if folderID.Valid {
		v := folderID.String
		d.FolderID = &v
	}
	if folderName.Valid && folderName.String != "" {
		d.FolderName = folderName.String
	} else {
		d.FolderName = "Racine"
	}
	if pwdHash.Valid && pwdHash.String != "" {
		v := pwdHash.String
		d.PasswordHash = &v
		d.HasPassword = true
	}
	if expiresAt.Valid {
		v := expiresAt.Int64
		d.ExpiresAt = &v
	}
	if maxFiles.Valid {
		v := int(maxFiles.Int64)
		d.MaxFiles = &v
	}
	if maxTotal.Valid {
		v := maxTotal.Int64
		d.MaxTotalBytes = &v
	}
	if maxFile.Valid {
		v := maxFile.Int64
		d.MaxFileBytes = &v
	}
	return d, nil
}

func (r *SQLiteRepo) ListUserDropLinks(ctx context.Context, userID string) ([]DropLink, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT d.id, d.token, d.user_id, d.folder_id, d.title, d.password_hash,
		       d.expires_at, d.max_files, d.max_total_bytes, d.max_file_bytes,
		       d.uploaded_count, d.uploaded_bytes, d.created_at,
		       COALESCE(f.name, '')
		FROM drop_links d
		LEFT JOIN folders f ON f.id = d.folder_id AND f.deleted_at IS NULL
		WHERE d.user_id = ?
		ORDER BY d.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DropLink, 0)
	for rows.Next() {
		d, err := scanDropLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) GetDropLinkByToken(ctx context.Context, token string) (DropLink, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT d.id, d.token, d.user_id, d.folder_id, d.title, d.password_hash,
		       d.expires_at, d.max_files, d.max_total_bytes, d.max_file_bytes,
		       d.uploaded_count, d.uploaded_bytes, d.created_at,
		       COALESCE(f.name, '')
		FROM drop_links d
		LEFT JOIN folders f ON f.id = d.folder_id AND f.deleted_at IS NULL
		WHERE d.token = ?`, token)
	d, err := scanDropLink(row)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

func (r *SQLiteRepo) DeleteDropLink(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM drop_links WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) RecordDropUpload(ctx context.Context, id string, addedBytes int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE drop_links
		SET uploaded_count = uploaded_count + 1,
		    uploaded_bytes = uploaded_bytes + ?
		WHERE id = ?`, addedBytes, id)
	return err
}
