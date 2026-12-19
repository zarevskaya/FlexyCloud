package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// EnsureFolderPath crée (ou réutilise) toute une chaîne de sous-dossiers de façon idempotente.
func (r *SQLiteRepo) EnsureFolderPath(ctx context.Context, userID string, parentID *string, segments []string) (Folder, error) {
	if len(segments) == 0 {
		return Folder{}, errors.New("chemin vide")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, err
	}
	defer tx.Rollback()

	curParent := parentID
	if curParent != nil {
		var exists int
		if err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
			*curParent, userID,
		).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Folder{}, ErrNotFound
			}
			return Folder{}, err
		}
	}

	var leaf Folder
	now := time.Now().Unix()

	for _, seg := range segments {
		var existing Folder
		var p sql.NullString
		var qErr error
		if curParent == nil {
			qErr = tx.QueryRowContext(ctx,
				`SELECT id, user_id, parent_id, name, created_at
				 FROM folders WHERE user_id = ? AND parent_id IS NULL AND name = ? AND deleted_at IS NULL`,
				userID, seg,
			).Scan(&existing.ID, &existing.UserID, &p, &existing.Name, &existing.CreatedAt)
		} else {
			qErr = tx.QueryRowContext(ctx,
				`SELECT id, user_id, parent_id, name, created_at
				 FROM folders WHERE user_id = ? AND parent_id = ? AND name = ? AND deleted_at IS NULL`,
				userID, *curParent, seg,
			).Scan(&existing.ID, &existing.UserID, &p, &existing.Name, &existing.CreatedAt)
		}
		if qErr == nil {
			if p.Valid {
				existing.ParentID = &p.String
			}
			leaf = existing
			idCopy := existing.ID
			curParent = &idCopy
			continue
		}
		if !errors.Is(qErr, sql.ErrNoRows) {
			return Folder{}, qErr
		}

		f := Folder{
			ID:        uuid.NewString(),
			UserID:    userID,
			ParentID:  curParent,
			Name:      seg,
			CreatedAt: now,
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO folders (id, user_id, parent_id, name, created_at) VALUES (?, ?, ?, ?, ?)`,
			f.ID, f.UserID, f.ParentID, f.Name, f.CreatedAt,
		); err != nil {
			return Folder{}, err
		}
		leaf = f
		idCopy := f.ID
		curParent = &idCopy
	}

	if err := tx.Commit(); err != nil {
		return Folder{}, err
	}
	return leaf, nil
}

// UpdateFileContent remplace atomiquement la clé de stockage, la taille et le SHA-256 d'un fichier édité,
// et renvoie l'ancienne clé de stockage pour suppression sûre après commit.
func (r *SQLiteRepo) UpdateFileContent(ctx context.Context, userID, fileID, newStorageKey string, newSize int64, newSHA256 string) (string, FileRecord, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", FileRecord{}, err
	}
	defer tx.Rollback()

	var f FileRecord
	var folder sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, created_at
		 FROM files WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		fileID, userID,
	).Scan(&f.ID, &f.UserID, &folder, &f.StorageKey, &f.Name, &f.Size, &f.MimeType, &f.SHA256, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", FileRecord{}, ErrNotFound
	}
	if err != nil {
		return "", FileRecord{}, err
	}
	if folder.Valid {
		f.FolderID = &folder.String
	}

	oldKey := f.StorageKey
	if _, err := tx.ExecContext(ctx,
		`UPDATE files SET storage_key = ?, size = ?, sha256 = ?
		 WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		newStorageKey, newSize, newSHA256, fileID, userID,
	); err != nil {
		return "", FileRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", FileRecord{}, err
	}

	f.StorageKey = newStorageKey
	f.Size = newSize
	f.SHA256 = newSHA256
	return oldKey, f, nil
}
