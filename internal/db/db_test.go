package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestSQLiteWALAndIsolation(t *testing.T) {
	ctx := context.Background()
	repo, err := Open(ctx, filepath.Join(t.TempDir(), "cloud.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer repo.Close()

	// Vérifie que SQLite tourne bien en WAL et avec foreign_keys = 1.
	var mode string
	if err := repo.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("expected WAL mode, got %q (err=%v)", mode, err)
	}
	var fk int
	if err := repo.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d (err=%v)", fk, err)
	}

	if err := repo.CreateUser(ctx, User{ID: "u1", Username: "alice", PasswordHash: "h1", Role: "admin"}); err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	if err := repo.CreateUser(ctx, User{ID: "u2", Username: "bob", PasswordHash: "h2", Role: "user"}); err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	if err := repo.CreateUser(ctx, User{ID: "u3", Username: "ALICE", PasswordHash: "h3"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for case-insensitive duplicate username, got %v", err)
	}

	// Dossier + fichier appartenant à Alice
	if err := repo.CreateFolder(ctx, Folder{ID: "d1", UserID: "u1", Name: "Photos"}); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	d1 := "d1"
	if err := repo.CreateFile(ctx, FileRecord{
		ID: "f1", UserID: "u1", FolderID: &d1, StorageKey: "11111111-1111-4111-8111-111111111111",
		Name: "vacances.jpg", Size: 1234, MimeType: "image/jpeg", SHA256: "abc",
	}); err != nil {
		t.Fatalf("CreateFile: %v", err)
	}

	// Bob ne peut ni lire le dossier ni le fichier d'Alice (anti-IDOR)
	if _, err := repo.GetFolder(ctx, "u2", "d1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-user GetFolder, got %v", err)
	}
	if _, err := repo.GetFile(ctx, "u2", "f1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-user GetFile, got %v", err)
	}
	if _, err := repo.DeleteFile(ctx, "u2", "f1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-user DeleteFile, got %v", err)
	}

	used, err := repo.UserUsedBytes(ctx, "u1")
	if err != nil || used != 1234 {
		t.Fatalf("expected used=1234, got %d (err=%v)", used, err)
	}

	// Suppression récursive du dossier : retourne les clés physiques à purger
	keys, err := repo.DeleteFolderTree(ctx, "u1", "d1")
	if err != nil {
		t.Fatalf("DeleteFolderTree: %v", err)
	}
	if len(keys) != 1 || keys[0] != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("unexpected keys returned: %v", keys)
	}
	if _, err := repo.GetFile(ctx, "u1", "f1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected cascaded file deletion, got %v", err)
	}
}
