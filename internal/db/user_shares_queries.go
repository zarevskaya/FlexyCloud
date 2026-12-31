package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type DirectoryUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

type UserShare struct {
	ID                string  `json:"id"`
	OwnerID           string  `json:"ownerId"`
	OwnerUsername     string  `json:"ownerUsername"`
	RecipientID       string  `json:"recipientId"`
	RecipientUsername string  `json:"recipientUsername"`
	Kind              string  `json:"kind"` // "file" | "folder"
	FolderID          *string `json:"folderId"`
	FileID            *string `json:"fileId"`
	ItemName          string  `json:"itemName"`
	Permission        string  `json:"permission"` // "read" | "write"
	CreatedAt         int64   `json:"createdAt"`
}

func (r *SQLiteRepo) ListUserDirectory(ctx context.Context, excludeUserID string) ([]DirectoryUser, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, username
		FROM users
		WHERE id <> ?
		ORDER BY LOWER(username) ASC
	`, excludeUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []DirectoryUser{}
	for rows.Next() {
		var u DirectoryUser
		if err := rows.Scan(&u.ID, &u.Username); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) CreateUserShare(ctx context.Context, s UserShare) (UserShare, error) {
	if s.CreatedAt == 0 {
		s.CreatedAt = time.Now().Unix()
	}
	// Si un partage identique (owner, recipient, target) existe déjà, on met à jour sa permission.
	var existingID string
	var err error
	if s.FolderID != nil {
		err = r.db.QueryRowContext(ctx, `
			SELECT id FROM user_shares
			WHERE owner_id = ? AND recipient_id = ? AND folder_id = ?
		`, s.OwnerID, s.RecipientID, *s.FolderID).Scan(&existingID)
	} else if s.FileID != nil {
		err = r.db.QueryRowContext(ctx, `
			SELECT id FROM user_shares
			WHERE owner_id = ? AND recipient_id = ? AND file_id = ?
		`, s.OwnerID, s.RecipientID, *s.FileID).Scan(&existingID)
	}
	if err == nil && existingID != "" {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE user_shares SET permission = ? WHERE id = ? AND owner_id = ?
		`, s.Permission, existingID, s.OwnerID); err != nil {
			return UserShare{}, err
		}
		s.ID = existingID
		return s, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return UserShare{}, err
	}

	_, err = r.db.ExecContext(ctx, `
		INSERT INTO user_shares (id, owner_id, recipient_id, folder_id, file_id, permission, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, s.ID, s.OwnerID, s.RecipientID, s.FolderID, s.FileID, s.Permission, s.CreatedAt)
	if err != nil {
		return UserShare{}, err
	}
	return s, nil
}

func (r *SQLiteRepo) UpdateUserSharePermission(ctx context.Context, ownerID, shareID, permission string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE user_shares SET permission = ? WHERE id = ? AND owner_id = ?
	`, permission, shareID, ownerID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) DeleteUserShare(ctx context.Context, ownerID, shareID string) error {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM user_shares WHERE id = ? AND owner_id = ?
	`, shareID, ownerID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

const userShareSelect = `
	SELECT us.id, us.owner_id, uo.username, us.recipient_id, ur.username,
	       us.folder_id, us.file_id,
	       COALESCE(fo.name, fi.name, '') AS item_name,
	       us.permission, us.created_at
	FROM user_shares us
	JOIN users uo ON uo.id = us.owner_id
	JOIN users ur ON ur.id = us.recipient_id
	LEFT JOIN folders fo ON fo.id = us.folder_id AND fo.deleted_at IS NULL
	LEFT JOIN files fi ON fi.id = us.file_id AND fi.deleted_at IS NULL
`

func scanUserShare(row interface{ Scan(...any) error }) (UserShare, error) {
	var s UserShare
	var folderID, fileID sql.NullString
	err := row.Scan(
		&s.ID, &s.OwnerID, &s.OwnerUsername, &s.RecipientID, &s.RecipientUsername,
		&folderID, &fileID, &s.ItemName, &s.Permission, &s.CreatedAt,
	)
	if err != nil {
		return UserShare{}, err
	}
	if folderID.Valid {
		v := folderID.String
		s.FolderID = &v
		s.Kind = "folder"
	} else if fileID.Valid {
		v := fileID.String
		s.FileID = &v
		s.Kind = "file"
	}
	return s, nil
}

func (r *SQLiteRepo) ListUserSharesSent(ctx context.Context, ownerID string) ([]UserShare, error) {
	rows, err := r.db.QueryContext(ctx, userShareSelect+`
		WHERE us.owner_id = ?
		  AND (fo.id IS NOT NULL OR fi.id IS NOT NULL)
		ORDER BY us.created_at DESC
	`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []UserShare{}
	for rows.Next() {
		s, err := scanUserShare(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) ListUserSharesReceived(ctx context.Context, recipientID string) ([]UserShare, error) {
	rows, err := r.db.QueryContext(ctx, userShareSelect+`
		WHERE us.recipient_id = ?
		  AND (fo.id IS NOT NULL OR fi.id IS NOT NULL)
		ORDER BY us.created_at DESC
	`, recipientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []UserShare{}
	for rows.Next() {
		s, err := scanUserShare(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) GetUserShareForRecipient(ctx context.Context, recipientID, shareID string) (UserShare, error) {
	row := r.db.QueryRowContext(ctx, userShareSelect+`
		WHERE us.id = ? AND us.recipient_id = ?
		  AND (fo.id IS NOT NULL OR fi.id IS NOT NULL)
	`, shareID, recipientID)
	s, err := scanUserShare(row)
	if errors.Is(err, sql.ErrNoRows) {
		return UserShare{}, ErrNotFound
	}
	return s, err
}
