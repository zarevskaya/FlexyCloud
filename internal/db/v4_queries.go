package db

import (
	"context"
	"database/sql"
	"time"
)

/* ---------- Purge automatique de la corbeille ---------- */

// PurgeExpiredTrash supprime définitivement tous les fichiers et dossiers en corbeille depuis cutoffUnix ou avant,
// et renvoie les clés de stockage physiques à effacer du disque.
func (r *SQLiteRepo) PurgeExpiredTrash(ctx context.Context, cutoffUnix int64) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Collecte les clés de tous les fichiers qui seront supprimés :
	// - fichiers directement mis en corbeille avant cutoffUnix
	// - fichiers situés dans des dossiers mis en corbeille avant cutoffUnix (ON DELETE CASCADE)
	rows, err := tx.QueryContext(ctx,
		`WITH RECURSIVE expired_folders(id) AS (
			SELECT id FROM folders WHERE deleted_at IS NOT NULL AND deleted_at <= ?
			UNION ALL
			SELECT c.id FROM folders c JOIN expired_folders ef ON c.parent_id = ef.id
		),
		del_files(id, storage_key) AS (
			SELECT id, storage_key FROM files
			WHERE (deleted_at IS NOT NULL AND deleted_at <= ?)
			   OR folder_id IN (SELECT id FROM expired_folders)
		)
		SELECT storage_key FROM del_files
		UNION
		SELECT fv.storage_key FROM file_versions fv WHERE fv.file_id IN (SELECT id FROM del_files)`,
		cutoffUnix, cutoffUnix,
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
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM files WHERE deleted_at IS NOT NULL AND deleted_at <= ?`, cutoffUnix,
	); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM folders WHERE deleted_at IS NOT NULL AND deleted_at <= ?`, cutoffUnix,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

// PurgeExpiredTrashForUser supprime définitivement les fichiers et dossiers en corbeille
// d'un utilisateur spécifique antérieurs à cutoffUnix.
func (r *SQLiteRepo) PurgeExpiredTrashForUser(ctx context.Context, userID string, cutoffUnix int64) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx,
		`WITH RECURSIVE expired_folders(id) AS (
			SELECT id FROM folders WHERE user_id = ? AND deleted_at IS NOT NULL AND deleted_at <= ?
			UNION ALL
			SELECT c.id FROM folders c JOIN expired_folders ef ON c.parent_id = ef.id
		),
		del_files(id, storage_key) AS (
			SELECT id, storage_key FROM files
			WHERE user_id = ? AND (
				(deleted_at IS NOT NULL AND deleted_at <= ?)
				OR folder_id IN (SELECT id FROM expired_folders)
			)
		)
		SELECT storage_key FROM del_files
		UNION
		SELECT fv.storage_key FROM file_versions fv WHERE fv.file_id IN (SELECT id FROM del_files)`,
		userID, cutoffUnix, userID, cutoffUnix,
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
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM files WHERE user_id = ? AND deleted_at IS NOT NULL AND deleted_at <= ?`, userID, cutoffUnix,
	); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM folders WHERE user_id = ? AND deleted_at IS NOT NULL AND deleted_at <= ?`, userID, cutoffUnix,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

// ListAllActiveFiles retourne tous les fichiers actifs (hors corbeille) pour l'analyse antivirus programmée.
func (r *SQLiteRepo) ListAllActiveFiles(ctx context.Context) ([]FileRecord, error) {
	rows, err := r.readDB().QueryContext(ctx,
		`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
		 FROM files
		 WHERE deleted_at IS NULL
		 ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileRecord{}
	for rows.Next() {
		var f FileRecord
		var starred int
		if err := rows.Scan(&f.ID, &f.UserID, &f.FolderID, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &starred, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.Starred = starred == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

// ListUserActiveFiles retourne uniquement les fichiers actifs d'un utilisateur donné (filtré côté SQL).
func (r *SQLiteRepo) ListUserActiveFiles(ctx context.Context, userID string) ([]FileRecord, error) {
	rows, err := r.readDB().QueryContext(ctx,
		`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
		 FROM files
		 WHERE user_id = ? AND deleted_at IS NULL
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileRecord{}
	for rows.Next() {
		var f FileRecord
		var starred int
		if err := rows.Scan(&f.ID, &f.UserID, &f.FolderID, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &starred, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.Starred = starred == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) ListUserMediaFiles(ctx context.Context, userID, kind string) ([]FileRecord, error) {
	var query string
	switch kind {
	case "image":
		query = `SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		         FROM files
		         WHERE user_id = ? AND deleted_at IS NULL
		           AND mime_type LIKE 'image/%' AND mime_type != 'image/svg+xml'
		         ORDER BY created_at DESC`
	case "video":
		query = `SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		         FROM files
		         WHERE user_id = ? AND deleted_at IS NULL
		           AND mime_type LIKE 'video/%'
		         ORDER BY created_at DESC`
	default:
		query = `SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		         FROM files
		         WHERE user_id = ? AND deleted_at IS NULL
		           AND ((mime_type LIKE 'image/%' AND mime_type != 'image/svg+xml') OR mime_type LIKE 'video/%')
		         ORDER BY created_at DESC`
	}
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileRecord{}
	for rows.Next() {
		var f FileRecord
		if err := rows.Scan(&f.ID, &f.UserID, &f.FolderID, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

/* ---------- Journal d'activité / Audit ---------- */

func (r *SQLiteRepo) RecordAudit(ctx context.Context, e AuditEntry) error {
	if e.CreatedAt == 0 {
		e.CreatedAt = time.Now().Unix()
	}
	okVal := 0
	if e.OK {
		okVal = 1
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO audit_logs (user_id, username, action, target, ip, ok, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.UserID, e.Username, e.Action, e.Target, e.IP, okVal, e.CreatedAt,
	)
	return err
}

func (r *SQLiteRepo) ListUserAudit(ctx context.Context, userID string, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, username, action, target, ip, ok, created_at
		 FROM audit_logs
		 WHERE user_id = ?
		 ORDER BY created_at DESC, id DESC
		 LIMIT ?`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

func (r *SQLiteRepo) ListAllAudit(ctx context.Context, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, username, action, target, ip, ok, created_at
		 FROM audit_logs
		 ORDER BY created_at DESC, id DESC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

func (r *SQLiteRepo) PruneOldAuditLogs(ctx context.Context, cutoffUnix int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM audit_logs WHERE created_at < ?`, cutoffUnix)
	return err
}

func scanAuditRows(rows *sql.Rows) ([]AuditEntry, error) {
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var uid sql.NullString
		var okInt int
		if err := rows.Scan(&e.ID, &uid, &e.Username, &e.Action, &e.Target, &e.IP, &okInt, &e.CreatedAt); err != nil {
			return nil, err
		}
		if uid.Valid {
			e.UserID = &uid.String
		}
		e.OK = okInt != 0
		out = append(out, e)
	}
	return out, rows.Err()
}
