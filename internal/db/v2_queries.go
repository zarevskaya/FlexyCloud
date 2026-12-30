package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
)

/* ---------- Liste globale, renommage et déplacement ---------- */

func (r *SQLiteRepo) ListAllFolders(ctx context.Context, userID string) ([]Folder, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, parent_id, name, color, is_starred, created_at
		 FROM folders WHERE user_id = ? AND deleted_at IS NULL
		 ORDER BY name COLLATE NOCASE ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Folder{}
	for rows.Next() {
		var f Folder
		var parent, col sql.NullString
		var starred int
		if err := rows.Scan(&f.ID, &f.UserID, &parent, &f.Name, &col, &starred, &f.CreatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			f.ParentID = &parent.String
		}
		if col.Valid && col.String != "" {
			f.Color = &col.String
		}
		f.Starred = starred == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) UpdateFolder(ctx context.Context, userID, folderID, newName string, newParentID *string, newColor *string) (Folder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, err
	}
	defer tx.Rollback()

	var cur Folder
	var curParent sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT id, user_id, parent_id, name, created_at
		 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		folderID, userID,
	).Scan(&cur.ID, &cur.UserID, &curParent, &cur.Name, &cur.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Folder{}, ErrNotFound
	}
	if err != nil {
		return Folder{}, err
	}

	if newParentID != nil {
		if *newParentID == folderID {
			return Folder{}, ErrCycle
		}
		var exists int
		if err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
			*newParentID, userID,
		).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Folder{}, ErrNotFound
			}
			return Folder{}, err
		}
		// Vérifie que newParentID n'est pas un descendant de folderID
		var isDesc int
		err := tx.QueryRowContext(ctx,
			`WITH RECURSIVE sub(id, depth) AS (
				SELECT id, 0 FROM folders WHERE id = ? AND user_id = ?
				UNION ALL
				SELECT f.id, s.depth + 1 FROM folders f JOIN sub s ON f.parent_id = s.id
				WHERE f.user_id = ? AND s.depth < 64
			)
			SELECT 1 FROM sub WHERE id = ? LIMIT 1`,
			folderID, userID, userID, *newParentID,
		).Scan(&isDesc)
		if err == nil && isDesc == 1 {
			return Folder{}, ErrCycle
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Folder{}, err
		}
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE folders SET name = ?, parent_id = ?, color = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		newName, newParentID, newColor, folderID, userID,
	)
	if isUniqueErr(err) {
		return Folder{}, ErrConflict
	}
	if err != nil {
		return Folder{}, err
	}
	if err := tx.Commit(); err != nil {
		return Folder{}, err
	}
	cur.Name = newName
	cur.ParentID = newParentID
	cur.Color = newColor
	return cur, nil
}

func (r *SQLiteRepo) UpdateFile(ctx context.Context, userID, fileID, newName string, newFolderID *string) (FileRecord, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return FileRecord{}, err
	}
	defer tx.Rollback()

	var cur FileRecord
	var curFolder sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		 FROM files WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		fileID, userID,
	).Scan(&cur.ID, &cur.UserID, &curFolder, &cur.StorageKey, &cur.Name, &cur.Size, &cur.MimeType, &cur.SHA256, &cur.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRecord{}, ErrNotFound
	}
	if err != nil {
		return FileRecord{}, err
	}

	if newFolderID != nil {
		var exists int
		if err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
			*newFolderID, userID,
		).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return FileRecord{}, ErrNotFound
			}
			return FileRecord{}, err
		}
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE files SET name = ?, folder_id = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		newName, newFolderID, fileID, userID,
	)
	if isUniqueErr(err) {
		return FileRecord{}, ErrConflict
	}
	if err != nil {
		return FileRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return FileRecord{}, err
	}
	cur.Name = newName
	cur.FolderID = newFolderID
	return cur, nil
}

/* ---------- Corbeille (soft delete, restauration, purge) ---------- */

func (r *SQLiteRepo) TrashFile(ctx context.Context, userID, fileID string) error {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx,
		`UPDATE files SET deleted_at = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		now, fileID, userID,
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

func (r *SQLiteRepo) TrashFolderTree(ctx context.Context, userID, folderID string) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		folderID, userID,
	).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}

	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx,
		`WITH RECURSIVE sub(id) AS (
			SELECT id FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT f.id FROM folders f JOIN sub s ON f.parent_id = s.id
			WHERE f.user_id = ? AND f.deleted_at IS NULL
		)
		UPDATE folders SET deleted_at = ? WHERE user_id = ? AND id IN (SELECT id FROM sub)`,
		folderID, userID, userID, now, userID,
	); err != nil {
		return 0, err
	}

	res, err := tx.ExecContext(ctx,
		`WITH RECURSIVE sub(id) AS (
			SELECT id FROM folders WHERE id = ? AND user_id = ?
			UNION ALL
			SELECT f.id FROM folders f JOIN sub s ON f.parent_id = s.id WHERE f.user_id = ?
		)
		UPDATE files SET deleted_at = ?
		WHERE user_id = ? AND deleted_at IS NULL AND folder_id IN (SELECT id FROM sub)`,
		folderID, userID, userID, now, userID,
	)
	if err != nil {
		return 0, err
	}
	filesAffected, _ := res.RowsAffected()

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(filesAffected), nil
}

func (r *SQLiteRepo) TrashCount(ctx context.Context, userID string) (int, error) {
	var fCount, dCount int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM folders f
		 WHERE f.user_id = ? AND f.deleted_at IS NOT NULL
		   AND (f.parent_id IS NULL OR EXISTS (
		        SELECT 1 FROM folders p WHERE p.id = f.parent_id AND p.deleted_at IS NULL
		   ))`, userID,
	).Scan(&dCount); err != nil {
		return 0, err
	}
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM files f
		 WHERE f.user_id = ? AND f.deleted_at IS NOT NULL
		   AND (f.folder_id IS NULL OR EXISTS (
		        SELECT 1 FROM folders p WHERE p.id = f.folder_id AND p.deleted_at IS NULL
		   ))`, userID,
	).Scan(&fCount); err != nil {
		return 0, err
	}
	return dCount + fCount, nil
}

func (r *SQLiteRepo) ListTrash(ctx context.Context, userID string) (TrashList, error) {
	out := TrashList{
		Folders: []Folder{},
		Files:   []FileRecord{},
	}

	// Dossiers racine dans la corbeille (parent absent ou non supprimé)
	fRows, err := r.db.QueryContext(ctx,
		`SELECT f.id, f.user_id, f.parent_id, f.name, f.created_at, f.deleted_at
		 FROM folders f
		 WHERE f.user_id = ? AND f.deleted_at IS NOT NULL
		   AND (f.parent_id IS NULL OR EXISTS (
		        SELECT 1 FROM folders p WHERE p.id = f.parent_id AND p.deleted_at IS NULL
		   ))
		 ORDER BY f.deleted_at DESC, f.name COLLATE NOCASE ASC`, userID)
	if err != nil {
		return TrashList{}, err
	}
	for fRows.Next() {
		var f Folder
		var parent sql.NullString
		var del sql.NullInt64
		if err := fRows.Scan(&f.ID, &f.UserID, &parent, &f.Name, &f.CreatedAt, &del); err != nil {
			fRows.Close()
			return TrashList{}, err
		}
		if parent.Valid {
			f.ParentID = &parent.String
		}
		if del.Valid {
			f.DeletedAt = &del.Int64
		}
		out.Folders = append(out.Folders, f)
	}
	fRows.Close()
	if err := fRows.Err(); err != nil {
		return TrashList{}, err
	}

	// Fichiers racine dans la corbeille (dossier parent absent ou non supprimé)
	rows, err := r.db.QueryContext(ctx,
		`SELECT f.id, f.user_id, f.folder_id, f.storage_key, f.name, f.size, f.mime_type, f.sha256, f.created_at, f.deleted_at
		 FROM files f
		 WHERE f.user_id = ? AND f.deleted_at IS NOT NULL
		   AND (f.folder_id IS NULL OR EXISTS (
		        SELECT 1 FROM folders p WHERE p.id = f.folder_id AND p.deleted_at IS NULL
		   ))
		 ORDER BY f.deleted_at DESC, f.name COLLATE NOCASE ASC`, userID)
	if err != nil {
		return TrashList{}, err
	}
	for rows.Next() {
		var f FileRecord
		var folder sql.NullString
		var del sql.NullInt64
		if err := rows.Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &f.CreatedAt, &del); err != nil {
			rows.Close()
			return TrashList{}, err
		}
		if folder.Valid {
			f.FolderID = &folder.String
		}
		if del.Valid {
			f.DeletedAt = &del.Int64
		}
		out.Files = append(out.Files, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return TrashList{}, err
	}

	if err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(size), 0) FROM files WHERE user_id = ? AND deleted_at IS NOT NULL`, userID,
	).Scan(&out.TotalBytes); err != nil {
		return TrashList{}, err
	}
	out.Count = len(out.Folders) + len(out.Files)
	return out, nil
}

func appendRestoredSuffix(name string, attempt int) string {
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		base = name
		ext = ""
	}
	if attempt <= 1 {
		return fmt.Sprintf("%s (restauré)%s", base, ext)
	}
	return fmt.Sprintf("%s (restauré %d)%s", base, attempt, ext)
}

func (r *SQLiteRepo) RestoreFile(ctx context.Context, userID, fileID string) (FileRecord, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return FileRecord{}, err
	}
	defer tx.Rollback()

	var f FileRecord
	var folder sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		 FROM files WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`,
		fileID, userID,
	).Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRecord{}, ErrNotFound
	}
	if err != nil {
		return FileRecord{}, err
	}

	var targetFolder *string
	if folder.Valid {
		var alive int
		if err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
			folder.String, userID,
		).Scan(&alive); err == nil {
			s := folder.String
			targetFolder = &s
		}
	}

	name := f.Name
	for attempt := 0; attempt < 20; attempt++ {
		if attempt > 0 {
			name = appendRestoredSuffix(f.Name, attempt)
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE files SET deleted_at = NULL, folder_id = ?, name = ?
			 WHERE id = ? AND user_id = ?`,
			targetFolder, name, fileID, userID,
		)
		if err == nil {
			break
		}
		if !isUniqueErr(err) {
			return FileRecord{}, err
		}
	}
	if err != nil {
		return FileRecord{}, ErrConflict
	}

	if err := tx.Commit(); err != nil {
		return FileRecord{}, err
	}
	f.FolderID = targetFolder
	f.Name = name
	f.DeletedAt = nil
	return f, nil
}

func (r *SQLiteRepo) RestoreFolderTree(ctx context.Context, userID, folderID string) (Folder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, err
	}
	defer tx.Rollback()

	var f Folder
	var parent sql.NullString
	var delAt int64
	err = tx.QueryRowContext(ctx,
		`SELECT id, user_id, parent_id, name, created_at, deleted_at
		 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`,
		folderID, userID,
	).Scan(&f.ID, &f.UserID, &parent, &f.Name, &f.CreatedAt, &delAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Folder{}, ErrNotFound
	}
	if err != nil {
		return Folder{}, err
	}

	var targetParent *string
	if parent.Valid {
		var alive int
		if err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
			parent.String, userID,
		).Scan(&alive); err == nil {
			s := parent.String
			targetParent = &s
		}
	}

	// Restaure le dossier racine avec gestion automatique de collision de nom
	name := f.Name
	for attempt := 0; attempt < 20; attempt++ {
		if attempt > 0 {
			name = appendRestoredSuffix(f.Name, attempt)
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE folders SET deleted_at = NULL, parent_id = ?, name = ?
			 WHERE id = ? AND user_id = ?`,
			targetParent, name, folderID, userID,
		)
		if err == nil {
			break
		}
		if !isUniqueErr(err) {
			return Folder{}, err
		}
	}
	if err != nil {
		return Folder{}, ErrConflict
	}

	// Restaure les sous-dossiers supprimés en même temps (deleted_at >= delAt)
	if _, err := tx.ExecContext(ctx,
		`WITH RECURSIVE sub(id) AS (
			SELECT id FROM folders WHERE id = ? AND user_id = ?
			UNION ALL
			SELECT c.id FROM folders c JOIN sub s ON c.parent_id = s.id
			WHERE c.user_id = ? AND c.deleted_at >= ?
		)
		UPDATE folders SET deleted_at = NULL
		WHERE user_id = ? AND id != ? AND id IN (SELECT id FROM sub)`,
		folderID, userID, userID, delAt, userID, folderID,
	); err != nil {
		return Folder{}, err
	}

	// Restaure les fichiers de l'arborescence supprimés en même temps (deleted_at >= delAt)
	if _, err := tx.ExecContext(ctx,
		`WITH RECURSIVE sub(id) AS (
			SELECT id FROM folders WHERE id = ? AND user_id = ?
			UNION ALL
			SELECT c.id FROM folders c JOIN sub s ON c.parent_id = s.id
			WHERE c.user_id = ? AND c.deleted_at IS NULL
		)
		UPDATE files SET deleted_at = NULL
		WHERE user_id = ? AND deleted_at >= ? AND folder_id IN (SELECT id FROM sub)`,
		folderID, userID, userID, userID, delAt,
	); err != nil {
		return Folder{}, err
	}

	if err := tx.Commit(); err != nil {
		return Folder{}, err
	}
	f.ParentID = targetParent
	f.Name = name
	f.DeletedAt = nil
	return f, nil
}

func (r *SQLiteRepo) PurgeFile(ctx context.Context, userID, fileID string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var mainKey string
	err = tx.QueryRowContext(ctx,
		`SELECT storage_key FROM files WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`,
		fileID, userID,
	).Scan(&mainKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	keys := []string{mainKey}
	rows, err := tx.QueryContext(ctx,
		`SELECT storage_key FROM file_versions WHERE file_id = ? AND user_id = ?`,
		fileID, userID,
	)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return nil, err
		}
		if k != "" && k != mainKey {
			keys = append(keys, k)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE id = ? AND user_id = ?`, fileID, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *SQLiteRepo) PurgeFolderTree(ctx context.Context, userID, folderID string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`,
		folderID, userID,
	).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	rows, err := tx.QueryContext(ctx,
		`WITH RECURSIVE sub(id) AS (
			SELECT id FROM folders WHERE id = ? AND user_id = ?
			UNION ALL
			SELECT f.id FROM folders f JOIN sub s ON f.parent_id = s.id WHERE f.user_id = ?
		),
		del_files(id, storage_key) AS (
			SELECT id, storage_key FROM files WHERE user_id = ? AND folder_id IN (SELECT id FROM sub)
		)
		SELECT storage_key FROM del_files
		UNION
		SELECT fv.storage_key FROM file_versions fv WHERE fv.file_id IN (SELECT id FROM del_files)`,
		folderID, userID, userID, userID,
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

	if _, err := tx.ExecContext(ctx, `DELETE FROM folders WHERE id = ? AND user_id = ?`, folderID, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *SQLiteRepo) EmptyTrash(ctx context.Context, userID string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx,
		`WITH RECURSIVE del_folders(id) AS (
			SELECT id FROM folders WHERE user_id = ? AND deleted_at IS NOT NULL
			UNION ALL
			SELECT c.id FROM folders c JOIN del_folders df ON c.parent_id = df.id WHERE c.user_id = ?
		),
		del_files(id, storage_key) AS (
			SELECT id, storage_key FROM files
			WHERE user_id = ? AND (deleted_at IS NOT NULL OR folder_id IN (SELECT id FROM del_folders))
		)
		SELECT storage_key FROM del_files
		UNION
		SELECT fv.storage_key FROM file_versions fv WHERE fv.file_id IN (SELECT id FROM del_files)`,
		userID, userID, userID,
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

	if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE user_id = ? AND deleted_at IS NOT NULL`, userID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM folders WHERE user_id = ? AND deleted_at IS NOT NULL`, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return keys, nil
}

/* ---------- Export ZIP d'un dossier ---------- */

func (r *SQLiteRepo) FolderArchiveEntries(ctx context.Context, userID, folderID string) (Folder, []ArchiveEntry, error) {
	root, err := r.GetFolder(ctx, userID, folderID)
	if err != nil {
		return Folder{}, nil, err
	}

	// Récupère tous les sous-dossiers actifs avec leur chemin relatif
	dRows, err := r.db.QueryContext(ctx,
		`WITH RECURSIVE tree(id, relpath, created_at, depth) AS (
			SELECT id, '', created_at, 0
			FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT f.id,
			       CASE WHEN t.relpath = '' THEN f.name ELSE t.relpath || '/' || f.name END,
			       f.created_at,
			       t.depth + 1
			FROM folders f JOIN tree t ON f.parent_id = t.id
			WHERE f.user_id = ? AND f.deleted_at IS NULL AND t.depth < 64
		)
		SELECT id, relpath, created_at FROM tree ORDER BY relpath ASC`,
		folderID, userID, userID,
	)
	if err != nil {
		return Folder{}, nil, err
	}
	defer dRows.Close()

	pathByID := make(map[string]string)
	var entries []ArchiveEntry
	for dRows.Next() {
		var id, rel string
		var created int64
		if err := dRows.Scan(&id, &rel, &created); err != nil {
			return Folder{}, nil, err
		}
		pathByID[id] = rel
		if rel != "" {
			entries = append(entries, ArchiveEntry{
				RelPath:   rel + "/",
				IsDir:     true,
				CreatedAt: created,
			})
		}
	}
	if err := dRows.Err(); err != nil {
		return Folder{}, nil, err
	}

	// Récupère tous les fichiers actifs dans ces dossiers
	fRows, err := r.db.QueryContext(ctx,
		`WITH RECURSIVE sub(id, depth) AS (
			SELECT id, 0 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL
			UNION ALL
			SELECT f.id, s.depth + 1 FROM folders f JOIN sub s ON f.parent_id = s.id
			WHERE f.user_id = ? AND f.deleted_at IS NULL AND s.depth < 64
		)
		SELECT folder_id, storage_key, name, size, mime_type, created_at
		FROM files
		WHERE user_id = ? AND deleted_at IS NULL AND folder_id IN (SELECT id FROM sub)
		ORDER BY name COLLATE NOCASE ASC`,
		folderID, userID, userID, userID,
	)
	if err != nil {
		return Folder{}, nil, err
	}
	defer fRows.Close()

	for fRows.Next() {
		var fid, key, name, mimeType string
		var size, created int64
		if err := fRows.Scan(&fid, &key, &name, &size, &mimeType, &created); err != nil {
			return Folder{}, nil, err
		}
		dirRel := pathByID[fid]
		rel := name
		if dirRel != "" {
			rel = dirRel + "/" + name
		}
		entries = append(entries, ArchiveEntry{
			RelPath:    rel,
			IsDir:      false,
			StorageKey: key,
			Size:       size,
			MimeType:   mimeType,
			CreatedAt:  created,
		})
	}
	if err := fRows.Err(); err != nil {
		return Folder{}, nil, err
	}
	return root, entries, nil
}

/* ---------- Recherche globale ---------- */

func escapeLike(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

func (r *SQLiteRepo) Search(ctx context.Context, userID, query string) (SearchResult, error) {
	pattern := escapeLike(strings.TrimSpace(query))
	out := SearchResult{
		Folders: []Folder{},
		Files:   []FileRecord{},
	}

	dRows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, parent_id, name, color, is_starred, created_at
		 FROM folders
		 WHERE user_id = ? AND deleted_at IS NULL AND name LIKE ? ESCAPE '\'
		 ORDER BY name COLLATE NOCASE ASC LIMIT 50`,
		userID, pattern,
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
		 WHERE user_id = ? AND deleted_at IS NULL AND name LIKE ? ESCAPE '\'
		 ORDER BY name COLLATE NOCASE ASC LIMIT 100`,
		userID, pattern,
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
