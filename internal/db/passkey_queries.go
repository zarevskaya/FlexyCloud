package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Passkey struct {
	ID              string `json:"id"`
	UserID          string `json:"-"`
	CredentialID    []byte `json:"-"`
	PublicKey       []byte `json:"-"`
	AttestationType string `json:"-"`
	AAGUID          []byte `json:"-"`
	SignCount       uint32 `json:"-"`
	CloneWarning    bool   `json:"-"`
	BackupEligible  bool   `json:"backupEligible"`
	BackupState     bool   `json:"backupState"`
	TransportsJSON  string `json:"-"`
	Name            string `json:"name"`
	CreatedAt       int64  `json:"createdAt"`
	LastUsedAt      *int64 `json:"lastUsedAt"`
}

func (r *SQLiteRepo) CreatePasskey(ctx context.Context, p Passkey) error {
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().Unix()
	}
	if p.TransportsJSON == "" {
		p.TransportsJSON = "[]"
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_passkeys (
			id, user_id, credential_id, public_key, attestation_type, aaguid,
			sign_count, clone_warning, backup_eligible, backup_state, transports,
			name, created_at, last_used_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		p.ID, p.UserID, p.CredentialID, p.PublicKey, p.AttestationType, p.AAGUID,
		p.SignCount, boolToInt(p.CloneWarning), boolToInt(p.BackupEligible), boolToInt(p.BackupState),
		p.TransportsJSON, p.Name, p.CreatedAt, p.LastUsedAt,
	)
	return err
}

func scanPasskey(row interface{ Scan(...any) error }) (Passkey, error) {
	var p Passkey
	var cloneWarn, backupElig, backupSt int
	var lastUsed sql.NullInt64
	err := row.Scan(
		&p.ID, &p.UserID, &p.CredentialID, &p.PublicKey, &p.AttestationType, &p.AAGUID,
		&p.SignCount, &cloneWarn, &backupElig, &backupSt, &p.TransportsJSON,
		&p.Name, &p.CreatedAt, &lastUsed,
	)
	if err != nil {
		return Passkey{}, err
	}
	p.CloneWarning = cloneWarn == 1
	p.BackupEligible = backupElig == 1
	p.BackupState = backupSt == 1
	if lastUsed.Valid {
		v := lastUsed.Int64
		p.LastUsedAt = &v
	}
	return p, nil
}

const passkeyCols = `
	id, user_id, credential_id, public_key, attestation_type, aaguid,
	sign_count, clone_warning, backup_eligible, backup_state, transports,
	name, created_at, last_used_at
`

func (r *SQLiteRepo) ListUserPasskeys(ctx context.Context, userID string) ([]Passkey, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+passkeyCols+` FROM user_passkeys
		WHERE user_id = ?
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Passkey{}
	for rows.Next() {
		p, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) GetPasskeyByCredentialID(ctx context.Context, credentialID []byte) (Passkey, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+passkeyCols+` FROM user_passkeys
		WHERE credential_id = ?
	`, credentialID)
	p, err := scanPasskey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Passkey{}, ErrNotFound
	}
	return p, err
}

func (r *SQLiteRepo) CountAllPasskeys(ctx context.Context) (int, error) {
	var n int
	err := r.readDB().QueryRowContext(ctx, `SELECT COUNT(*) FROM user_passkeys`).Scan(&n)
	return n, err
}

func (r *SQLiteRepo) UpdatePasskeyUsage(ctx context.Context, id string, signCount uint32, cloneWarning, backupEligible, backupState bool, now int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE user_passkeys
		SET sign_count = ?, clone_warning = ?, backup_eligible = ?, backup_state = ?, last_used_at = ?
		WHERE id = ?
	`, signCount, boolToInt(cloneWarning), boolToInt(backupEligible), boolToInt(backupState), now, id)
	return err
}

func (r *SQLiteRepo) RenamePasskey(ctx context.Context, userID, id, name string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE user_passkeys SET name = ? WHERE id = ? AND user_id = ?
	`, name, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) DeletePasskey(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM user_passkeys WHERE id = ? AND user_id = ?
	`, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
