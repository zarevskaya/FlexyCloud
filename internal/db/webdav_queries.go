package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

/* ---------- Montages WebDAV externes ---------- */

func scanWebDAVMount(scan func(dest ...any) error) (WebDAVMount, error) {
	var m WebDAVMount
	var skipTLS, readOnly, enabled int
	var targetUID, targetUname sql.NullString
	err := scan(
		&m.ID, &m.OwnerID, &m.Name, &m.Endpoint, &m.BasePath,
		&m.Username, &m.PasswordEnc, &skipTLS,
		&readOnly, &enabled, &m.Visibility, &targetUID, &m.CreatedAt, &targetUname,
	)
	if err != nil {
		return WebDAVMount{}, err
	}
	m.SkipTLSVerify = skipTLS == 1
	m.ReadOnly = readOnly == 1
	m.Enabled = enabled == 1
	m.HasPassword = m.PasswordEnc != ""
	if targetUID.Valid && targetUID.String != "" {
		v := targetUID.String
		m.TargetUserID = &v
	}
	if targetUname.Valid && targetUname.String != "" {
		m.TargetUsername = targetUname.String
	}
	return m, nil
}

const webdavMountSelectCols = `
	m.id, m.owner_id, m.name, m.endpoint, m.base_path,
	m.username, m.password_enc, m.skip_tls_verify,
	m.read_only, m.enabled, m.visibility, m.target_user_id, m.created_at, u.username
`

func (r *SQLiteRepo) CreateWebDAVMount(ctx context.Context, m WebDAVMount) error {
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().Unix()
	}
	if m.Visibility == "" {
		m.Visibility = "private"
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO webdav_mounts (
			id, owner_id, name, endpoint, base_path,
			username, password_enc, skip_tls_verify,
			read_only, enabled, visibility, target_user_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.OwnerID, m.Name, m.Endpoint, m.BasePath,
		m.Username, m.PasswordEnc, boolToInt(m.SkipTLSVerify),
		boolToInt(m.ReadOnly), boolToInt(m.Enabled), m.Visibility, m.TargetUserID, m.CreatedAt,
	)
	return err
}

func (r *SQLiteRepo) GetWebDAVMount(ctx context.Context, id string) (WebDAVMount, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+webdavMountSelectCols+`
		 FROM webdav_mounts m
		 LEFT JOIN users u ON u.id = m.target_user_id
		 WHERE m.id = ?`,
		id,
	)
	m, err := scanWebDAVMount(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return WebDAVMount{}, ErrNotFound
	}
	return m, err
}

func (r *SQLiteRepo) ListAllWebDAVMounts(ctx context.Context) ([]WebDAVMount, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+webdavMountSelectCols+`
		 FROM webdav_mounts m
		 LEFT JOIN users u ON u.id = m.target_user_id
		 ORDER BY m.name COLLATE NOCASE ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []WebDAVMount{}
	for rows.Next() {
		m, err := scanWebDAVMount(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) ListAccessibleWebDAVMounts(ctx context.Context, userID string, isAdmin bool) ([]WebDAVMount, error) {
	var rows *sql.Rows
	var err error
	if isAdmin {
		rows, err = r.db.QueryContext(ctx,
			`SELECT `+webdavMountSelectCols+`
			 FROM webdav_mounts m
			 LEFT JOIN users u ON u.id = m.target_user_id
			 WHERE m.enabled = 1 AND (m.owner_id = ? OR m.visibility = 'all' OR (m.visibility = 'user' AND m.target_user_id = ?))
			 ORDER BY m.name COLLATE NOCASE ASC`,
			userID, userID,
		)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT `+webdavMountSelectCols+`
			 FROM webdav_mounts m
			 LEFT JOIN users u ON u.id = m.target_user_id
			 WHERE m.enabled = 1 AND (m.visibility = 'all' OR (m.visibility = 'user' AND m.target_user_id = ?))
			 ORDER BY m.name COLLATE NOCASE ASC`,
			userID,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []WebDAVMount{}
	for rows.Next() {
		m, err := scanWebDAVMount(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) UpdateWebDAVMount(ctx context.Context, m WebDAVMount) (WebDAVMount, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE webdav_mounts
		 SET name = ?, endpoint = ?, base_path = ?, username = ?, password_enc = ?,
		     skip_tls_verify = ?, read_only = ?, enabled = ?, visibility = ?, target_user_id = ?
		 WHERE id = ?`,
		m.Name, m.Endpoint, m.BasePath, m.Username, m.PasswordEnc,
		boolToInt(m.SkipTLSVerify), boolToInt(m.ReadOnly), boolToInt(m.Enabled),
		m.Visibility, m.TargetUserID, m.ID,
	)
	if err != nil {
		return WebDAVMount{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return WebDAVMount{}, ErrNotFound
	}
	return r.GetWebDAVMount(ctx, m.ID)
}

func (r *SQLiteRepo) DeleteWebDAVMount(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM webdav_mounts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
