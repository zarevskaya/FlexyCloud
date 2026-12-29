package syncengine

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

func TestSyncEngineQuotaAndScanEnforced(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	repo, err := db.Open(ctx, filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer repo.Close()

	store, err := storage.NewLocal(filepath.Join(tmp, "storage"))
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}

	userID := uuid.NewString()
	quota := int64(16)
	if err := repo.CreateUser(ctx, db.User{
		ID:           userID,
		Username:     "alice",
		PasswordHash: "x",
		Role:         "user",
		QuotaBytes:   &quota,
	}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	target := newMemTarget()
	target.files["backup/big.bin"] = []byte(strings.Repeat("A", 64))
	target.mtime["backup/big.bin"] = time.Now().Unix()

	job := db.SyncJob{
		ID:          uuid.NewString(),
		UserID:      userID,
		Name:        "pull-quota",
		Direction:   "pull",
		TargetType:  "s3",
		TargetPath:  "backup",
		EncryptMode: "none",
	}

	// 1. Quota exceeded must fail download and leave 0 files locally
	_, err = RunWithOptions(ctx, repo, store, job, target, nil, RunOptions{
		MaxFileBytes: 1 << 20,
		QuotaBytes:   &quota,
	})
	if err == nil {
		t.Fatal("expected quota error when pulling 64-byte file into 16-byte quota")
	}
	files, _ := repo.ListFiles(ctx, userID, nil)
	if len(files) != 0 {
		t.Fatalf("expected 0 files after quota failure, got %d", len(files))
	}

	// 2. ScanBlob blocking must fail download and leave 0 files locally
	bigQuota := int64(1 << 20)
	_, err = RunWithOptions(ctx, repo, store, job, target, nil, RunOptions{
		MaxFileBytes: 1 << 20,
		QuotaBytes:   &bigQuota,
		ScanBlob: func(_ context.Context, _ string, _ string) (string, bool) {
			return "Eicar-Test-Signature", true
		},
	})
	if err == nil || !strings.Contains(err.Error(), "antivirus") {
		t.Fatalf("expected antivirus block error, got %v", err)
	}
	files, _ = repo.ListFiles(ctx, userID, nil)
	if len(files) != 0 {
		t.Fatalf("expected 0 files after antivirus block, got %d", len(files))
	}
}
