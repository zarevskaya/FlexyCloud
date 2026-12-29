package syncengine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

type memTarget struct {
	mu    sync.Mutex
	files map[string][]byte
	mtime map[string]int64
}

func newMemTarget() *memTarget {
	return &memTarget{
		files: make(map[string][]byte),
		mtime: make(map[string]int64),
	}
}

func (m *memTarget) ListRecursive(_ context.Context, basePath string) ([]RemoteEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []RemoteEntry
	b := strings.Trim(basePath, "/")
	for k, data := range m.files {
		if b != "" && !strings.HasPrefix(k, b+"/") {
			continue
		}
		rel := trimBase(b, k)
		out = append(out, RemoteEntry{
			RelPath: rel,
			Size:    int64(len(data)),
			ModTime: m.mtime[k],
		})
	}
	return out, nil
}

func (m *memTarget) Get(_ context.Context, basePath, relPath string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := joinRemote(basePath, relPath)
	b, ok := m.files[k]
	if !ok {
		return nil, io.EOF
	}
	cp := append([]byte(nil), b...)
	return io.NopCloser(bytes.NewReader(cp)), nil
}

func (m *memTarget) Put(_ context.Context, basePath, relPath string, r io.Reader, _ int64) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	k := joinRemote(basePath, relPath)
	m.files[k] = data
	m.mtime[k] = time.Now().Unix()
	return nil
}

func (m *memTarget) Delete(_ context.Context, basePath, relPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := joinRemote(basePath, relPath)
	delete(m.files, k)
	delete(m.mtime, k)
	return nil
}

func (m *memTarget) Close() error { return nil }

func TestSyncPushAndBiEncryptedFull(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	repo, err := db.Open(ctx, filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	store, err := storage.NewLocal(filepath.Join(tmp, "storage"))
	if err != nil {
		t.Fatal(err)
	}

	userID := uuid.NewString()
	if err := repo.CreateUser(ctx, db.User{
		ID:           userID,
		Username:     "alice",
		PasswordHash: "x",
		AuthProvider: "local",
		Role:         "admin",
		CreatedAt:    time.Now().Unix(),
	}); err != nil {
		t.Fatal(err)
	}

	// Crée un fichier local "notes.txt"
	keyLocal := uuid.NewString()
	res, err := store.Put(ctx, keyLocal, strings.NewReader("bonjour flexycloud"), 1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateFile(ctx, db.FileRecord{
		ID:         uuid.NewString(),
		UserID:     userID,
		StorageKey: keyLocal,
		Name:       "notes.txt",
		Size:       res.Size,
		MimeType:   "text/plain",
		SHA256:     res.SHA256,
		CreatedAt:  time.Now().Unix(),
	}); err != nil {
		t.Fatal(err)
	}

	salt, _ := NewSalt()
	encKey, _ := DeriveKey("super-secret-sync", salt)
	job := db.SyncJob{
		ID:             uuid.NewString(),
		UserID:         userID,
		Name:           "Backup S3 chiffré",
		TargetType:     "s3",
		TargetMountID:  "m1",
		TargetPath:     "backup",
		Direction:      "bi",
		ConflictPolicy: "keep_both",
		EncryptMode:    "full",
		Enabled:        true,
	}
	if err := repo.CreateSyncJob(ctx, job); err != nil {
		t.Fatal(err)
	}

	target := newMemTarget()

	// 1er passage : upload chiffré de notes.txt
	sum1, err := Run(ctx, repo, store, job, target, encKey, 10<<20)
	if err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	if sum1.Uploaded != 1 || sum1.Downloaded != 0 {
		t.Fatalf("unexpected sum1: %+v", sum1)
	}
	// Vérifie que le nom et le contenu ne sont PAS en clair sur la cible
	for k, data := range target.files {
		if strings.Contains(k, "notes.txt") {
			t.Fatalf("filename leaked in full encryption mode: %s", k)
		}
		if bytes.Contains(data, []byte("bonjour")) {
			t.Fatal("plaintext content leaked on target")
		}
	}

	// Ajoute un fichier chiffré sur la cible ("distant/rapport.txt") et relance en bidirectionnel
	encPath, _ := EncodeRemotePath("full", encKey, "distant/rapport.txt")
	er, _ := NewEncryptReader(strings.NewReader("contenu distant"), encKey)
	_ = target.Put(ctx, "backup", encPath, er, EncryptedSize(int64(len("contenu distant"))))

	sum2, err := Run(ctx, repo, store, job, target, encKey, 10<<20)
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if sum2.Downloaded != 1 || sum2.Skipped != 1 {
		t.Fatalf("unexpected sum2: %+v", sum2)
	}

	// Vérifie que distant/rapport.txt a bien été déchiffré en local
	tree, err := scanLocalTree(ctx, repo, userID, nil)
	if err != nil {
		t.Fatal(err)
	}
	item, ok := tree["distant/rapport.txt"]
	if !ok {
		t.Fatalf("expected distant/rapport.txt in local tree, got %v", tree)
	}
	rc, _, err := store.Get(ctx, item.File.StorageKey)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, _ := io.ReadAll(rc)
	if string(got) != "contenu distant" {
		t.Fatalf("got %q, want %q", string(got), "contenu distant")
	}
}

func TestSyncDryRunDeleteGuardAndBiSafeDelete(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	repo, err := db.Open(ctx, filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	store, err := storage.NewLocal(filepath.Join(tmp, "storage"))
	if err != nil {
		t.Fatal(err)
	}

	userID := uuid.NewString()
	_ = repo.CreateUser(ctx, db.User{
		ID:           userID,
		Username:     "bob",
		PasswordHash: "x",
		AuthProvider: "local",
		Role:         "user",
		CreatedAt:    time.Now().Unix(),
	})

	target := newMemTarget()
	// Remplit 12 fichiers sur le distant (aucun en local)
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("f%02d.txt", i)
		_ = target.Put(ctx, "mirror", name, strings.NewReader("data"), 4)
	}

	job := db.SyncJob{
		ID:              uuid.NewString(),
		UserID:          userID,
		Name:            "Miroir sécurisé",
		TargetType:      "s3",
		TargetMountID:   "m1",
		TargetPath:      "mirror",
		Direction:       "push",
		DeleteMirror:    true,
		ConflictPolicy:  "keep_both",
		EncryptMode:     "none",
		Concurrency:     3,
		MaxDeletePct:    30,
		ContinueOnError: true,
		Enabled:         true,
	}
	if err := repo.CreateSyncJob(ctx, job); err != nil {
		t.Fatal(err)
	}

	// 1. Dry-run doit signaler 12 suppressions + alerte garde-fou sans rien toucher
	dry, err := DryRun(ctx, repo, job, target, nil)
	if err != nil {
		t.Fatalf("DryRun: %v", err)
	}
	if dry.DeletedRemote != 12 || !dry.DeleteGuardAlert {
		t.Fatalf("expected 12 remote deletes + guard alert, got %+v", dry)
	}
	if len(target.files) != 12 {
		t.Fatalf("DryRun modified remote files: %d", len(target.files))
	}

	// 2. Run normal doit être bloqué AVANT toute suppression (12 fichiers intacts)
	_, err = RunWithOptions(ctx, repo, store, job, target, nil, RunOptions{})
	if !errors.Is(err, ErrDeleteGuardTriggered) {
		t.Fatalf("expected ErrDeleteGuardTriggered, got %v", err)
	}
	if len(target.files) != 12 {
		t.Fatalf("guard deleted files before stopping! remaining=%d", len(target.files))
	}

	// 3. Run avec ForceDeleteGuard=true doit exécuter les 12 suppressions
	sum, err := RunWithOptions(ctx, repo, store, job, target, nil, RunOptions{ForceDeleteGuard: true})
	if err != nil {
		t.Fatalf("forced run: %v", err)
	}
	if sum.Deleted != 12 || len(target.files) != 0 {
		t.Fatalf("expected 12 deleted and 0 remaining, got sum=%+v rem=%d", sum, len(target.files))
	}
}

type flakyTarget struct {
	*memTarget
	failPath string
}

func (f *flakyTarget) Put(ctx context.Context, basePath, relPath string, r io.Reader, size int64) error {
	if relPath == f.failPath {
		return errors.New("erreur réseau simulée")
	}
	return f.memTarget.Put(ctx, basePath, relPath, r, size)
}

func TestSyncContinueOnErrorAndParallelWorkers(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	repo, err := db.Open(ctx, filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	store, err := storage.NewLocal(filepath.Join(tmp, "storage"))
	if err != nil {
		t.Fatal(err)
	}

	userID := uuid.NewString()
	_ = repo.CreateUser(ctx, db.User{
		ID:           userID,
		Username:     "carol",
		PasswordHash: "x",
		AuthProvider: "local",
		Role:         "user",
		CreatedAt:    time.Now().Unix(),
	})

	for _, name := range []string{"ok1.txt", "broken.txt", "ok2.txt", "ok3.txt"} {
		k := uuid.NewString()
		res, _ := store.Put(ctx, k, strings.NewReader("hello "+name), 1024)
		_ = repo.CreateFile(ctx, db.FileRecord{
			ID:         uuid.NewString(),
			UserID:     userID,
			StorageKey: k,
			Name:       name,
			Size:       res.Size,
			MimeType:   "text/plain",
			SHA256:     res.SHA256,
			CreatedAt:  time.Now().Unix(),
		})
	}

	job := db.SyncJob{
		ID:              uuid.NewString(),
		UserID:          userID,
		Name:            "Parallèle tolérant",
		TargetType:      "s3",
		TargetMountID:   "m1",
		TargetPath:      "p",
		Direction:       "push",
		ConflictPolicy:  "keep_both",
		EncryptMode:     "none",
		Concurrency:     4,
		ContinueOnError: true,
		Enabled:         true,
	}
	if err := repo.CreateSyncJob(ctx, job); err != nil {
		t.Fatal(err)
	}

	ft := &flakyTarget{memTarget: newMemTarget(), failPath: "broken.txt"}
	sum, err := RunWithOptions(ctx, repo, store, job, ft, nil, RunOptions{})
	if err != nil {
		t.Fatalf("expected partial success without fatal err, got %v", err)
	}
	if sum.Uploaded != 3 || sum.Failed != 1 {
		t.Fatalf("expected 3 uploaded + 1 failed, got %+v", sum)
	}
	if len(sum.Details) != 4 {
		t.Fatalf("expected 4 detail entries, got %d", len(sum.Details))
	}
}
