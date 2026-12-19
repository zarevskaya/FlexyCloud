package db

import (
	"context"
	"database/sql"
	"errors"
)

/* ---------- Préférences utilisateur & fond d'écran ---------- */

func (r *SQLiteRepo) UpdateUserPreferences(ctx context.Context, userID, prefsJSON string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET preferences = ? WHERE id = ?`, prefsJSON, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) SetUserWallpaper(ctx context.Context, userID string, wallpaperKey *string) (*string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var old sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT wallpaper_key FROM users WHERE id = ?`, userID).Scan(&old); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET wallpaper_key = ? WHERE id = ?`, wallpaperKey, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if old.Valid && old.String != "" {
		s := old.String
		return &s, nil
	}
	return nil, nil
}

/* ---------- Paramètres globaux d'instance (branding) ---------- */

func (r *SQLiteRepo) GetAppSettings(ctx context.Context) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) SetAppSetting(ctx context.Context, key, value string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}
