package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

/* ---------- Montages S3 externes (RustFS, MinIO, Garage, R2, B2, AWS…) ---------- */

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func scanS3Mount(scan func(dest ...any) error) (S3Mount, error) {
	var m S3Mount
	var pathStyle, skipTLS, readOnly, enabled int
	var targetUID, targetUname sql.NullString
	err := scan(
		&m.ID, &m.OwnerID, &m.Name, &m.Endpoint, &m.Bucket, &m.Region, &m.Prefix,
		&m.AccessKey, &m.SecretKeyEnc, &pathStyle, &skipTLS, &readOnly, &enabled,
		&m.Visibility, &targetUID, &m.CreatedAt, &targetUname,
	)
	if err != nil {
		return S3Mount{}, err
	}
	m.PathStyle = pathStyle == 1
	m.SkipTLSVerify = skipTLS == 1
	m.ReadOnly = readOnly == 1
	m.Enabled = enabled == 1
	if targetUID.Valid && targetUID.String != "" {
		v := targetUID.String
		m.TargetUserID = &v
	}
	if targetUname.Valid && targetUname.String != "" {
		m.TargetUsername = targetUname.String
	}
	return m, nil
}

const s3MountSelectCols = `
	m.id, m.owner_id, m.name, m.endpoint, m.bucket, m.region, m.prefix,
	m.access_key, m.secret_key_enc, m.path_style, m.skip_tls_verify, m.read_only, m.enabled,
	m.visibility, m.target_user_id, m.created_at, u.username
`

func (r *SQLiteRepo) CreateS3Mount(ctx context.Context, m S3Mount) error {
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().Unix()
	}
	if m.Region == "" {
		m.Region = "us-east-1"
	}
	if m.Visibility == "" {
		m.Visibility = "private"
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO s3_mounts (
			id, owner_id, name, endpoint, bucket, region, prefix,
			access_key, secret_key_enc, path_style, skip_tls_verify, read_only, enabled,
			visibility, target_user_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.OwnerID, m.Name, m.Endpoint, m.Bucket, m.Region, m.Prefix,
		m.AccessKey, m.SecretKeyEnc, boolToInt(m.PathStyle), boolToInt(m.SkipTLSVerify), boolToInt(m.ReadOnly), boolToInt(m.Enabled),
		m.Visibility, m.TargetUserID, m.CreatedAt,
	)
	return err
}

func (r *SQLiteRepo) GetS3Mount(ctx context.Context, id string) (S3Mount, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+s3MountSelectCols+`
		 FROM s3_mounts m
		 LEFT JOIN users u ON u.id = m.target_user_id
		 WHERE m.id = ?`,
		id,
	)
	m, err := scanS3Mount(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return S3Mount{}, ErrNotFound
	}
	return m, err
}

func (r *SQLiteRepo) ListAllS3Mounts(ctx context.Context) ([]S3Mount, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+s3MountSelectCols+`
		 FROM s3_mounts m
		 LEFT JOIN users u ON u.id = m.target_user_id
		 ORDER BY m.name COLLATE NOCASE ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []S3Mount{}
	for rows.Next() {
		m, err := scanS3Mount(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListAccessibleS3Mounts renvoie uniquement les montages visibles par cet utilisateur :
// - visibility = 'all' : tous les comptes
// - visibility = 'user' : l'utilisateur ciblé (et le propriétaire admin)
// - visibility = 'private' : uniquement le propriétaire (admin)
func (r *SQLiteRepo) ListAccessibleS3Mounts(ctx context.Context, userID string, isAdmin bool) ([]S3Mount, error) {
	var rows *sql.Rows
	var err error
	if isAdmin {
		rows, err = r.db.QueryContext(ctx,
			`SELECT `+s3MountSelectCols+`
			 FROM s3_mounts m
			 LEFT JOIN users u ON u.id = m.target_user_id
			 WHERE m.enabled = 1 AND (m.owner_id = ? OR m.visibility = 'all' OR (m.visibility = 'user' AND m.target_user_id = ?))
			 ORDER BY m.name COLLATE NOCASE ASC`,
			userID, userID,
		)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT `+s3MountSelectCols+`
			 FROM s3_mounts m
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

	out := []S3Mount{}
	for rows.Next() {
		m, err := scanS3Mount(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) UpdateS3Mount(ctx context.Context, m S3Mount) (S3Mount, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE s3_mounts
		 SET name = ?, endpoint = ?, bucket = ?, region = ?, prefix = ?,
		     access_key = ?, secret_key_enc = ?, path_style = ?, skip_tls_verify = ?,
		     read_only = ?, enabled = ?, visibility = ?, target_user_id = ?
		 WHERE id = ?`,
		m.Name, m.Endpoint, m.Bucket, m.Region, m.Prefix,
		m.AccessKey, m.SecretKeyEnc, boolToInt(m.PathStyle), boolToInt(m.SkipTLSVerify),
		boolToInt(m.ReadOnly), boolToInt(m.Enabled), m.Visibility, m.TargetUserID, m.ID,
	)
	if err != nil {
		return S3Mount{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return S3Mount{}, ErrNotFound
	}
	return r.GetS3Mount(ctx, m.ID)
}

func (r *SQLiteRepo) DeleteS3Mount(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM s3_mounts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
