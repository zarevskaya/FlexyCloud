package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

/* ---------- Montages SFTP externes (SSH) ---------- */

func scanSFTPMount(scan func(dest ...any) error) (SFTPMount, error) {
	var m SFTPMount
	var readOnly, enabled int
	var targetUID, targetUname sql.NullString
	err := scan(
		&m.ID, &m.OwnerID, &m.Name, &m.Host, &m.Port, &m.Username, &m.BasePath,
		&m.AuthType, &m.SecretEnc, &m.PassphraseEnc, &m.HostFingerprint,
		&readOnly, &enabled, &m.Visibility, &targetUID, &m.CreatedAt, &targetUname,
	)
	if err != nil {
		return SFTPMount{}, err
	}
	m.ReadOnly = readOnly == 1
	m.Enabled = enabled == 1
	m.HasPassphrase = m.PassphraseEnc != ""
	if targetUID.Valid && targetUID.String != "" {
		v := targetUID.String
		m.TargetUserID = &v
	}
	if targetUname.Valid && targetUname.String != "" {
		m.TargetUsername = targetUname.String
	}
	return m, nil
}

const sftpMountSelectCols = `
	m.id, m.owner_id, m.name, m.host, m.port, m.username, m.base_path,
	m.auth_type, m.secret_enc, m.passphrase_enc, m.host_fingerprint,
	m.read_only, m.enabled, m.visibility, m.target_user_id, m.created_at, u.username
`

func (r *SQLiteRepo) CreateSFTPMount(ctx context.Context, m SFTPMount) error {
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().Unix()
	}
	if m.Port == 0 {
		m.Port = 22
	}
	if m.BasePath == "" {
		m.BasePath = "/"
	}
	if m.AuthType == "" {
		m.AuthType = "key"
	}
	if m.Visibility == "" {
		m.Visibility = "private"
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sftp_mounts (
			id, owner_id, name, host, port, username, base_path,
			auth_type, secret_enc, passphrase_enc, host_fingerprint,
			read_only, enabled, visibility, target_user_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.OwnerID, m.Name, m.Host, m.Port, m.Username, m.BasePath,
		m.AuthType, m.SecretEnc, m.PassphraseEnc, m.HostFingerprint,
		boolToInt(m.ReadOnly), boolToInt(m.Enabled), m.Visibility, m.TargetUserID, m.CreatedAt,
	)
	return err
}

func (r *SQLiteRepo) GetSFTPMount(ctx context.Context, id string) (SFTPMount, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+sftpMountSelectCols+`
		 FROM sftp_mounts m
		 LEFT JOIN users u ON u.id = m.target_user_id
		 WHERE m.id = ?`,
		id,
	)
	m, err := scanSFTPMount(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return SFTPMount{}, ErrNotFound
	}
	return m, err
}

func (r *SQLiteRepo) ListAllSFTPMounts(ctx context.Context) ([]SFTPMount, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+sftpMountSelectCols+`
		 FROM sftp_mounts m
		 LEFT JOIN users u ON u.id = m.target_user_id
		 ORDER BY m.name COLLATE NOCASE ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SFTPMount{}
	for rows.Next() {
		m, err := scanSFTPMount(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) ListAccessibleSFTPMounts(ctx context.Context, userID string, isAdmin bool) ([]SFTPMount, error) {
	var rows *sql.Rows
	var err error
	if isAdmin {
		rows, err = r.db.QueryContext(ctx,
			`SELECT `+sftpMountSelectCols+`
			 FROM sftp_mounts m
			 LEFT JOIN users u ON u.id = m.target_user_id
			 WHERE m.enabled = 1 AND (m.owner_id = ? OR m.visibility = 'all' OR (m.visibility = 'user' AND m.target_user_id = ?))
			 ORDER BY m.name COLLATE NOCASE ASC`,
			userID, userID,
		)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT `+sftpMountSelectCols+`
			 FROM sftp_mounts m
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

	out := []SFTPMount{}
	for rows.Next() {
		m, err := scanSFTPMount(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) UpdateSFTPMount(ctx context.Context, m SFTPMount) (SFTPMount, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE sftp_mounts
		 SET name = ?, host = ?, port = ?, username = ?, base_path = ?,
		     auth_type = ?, secret_enc = ?, passphrase_enc = ?, host_fingerprint = ?,
		     read_only = ?, enabled = ?, visibility = ?, target_user_id = ?
		 WHERE id = ?`,
		m.Name, m.Host, m.Port, m.Username, m.BasePath,
		m.AuthType, m.SecretEnc, m.PassphraseEnc, m.HostFingerprint,
		boolToInt(m.ReadOnly), boolToInt(m.Enabled), m.Visibility, m.TargetUserID, m.ID,
	)
	if err != nil {
		return SFTPMount{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return SFTPMount{}, ErrNotFound
	}
	return r.GetSFTPMount(ctx, m.ID)
}

func (r *SQLiteRepo) DeleteSFTPMount(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM sftp_mounts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
