package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestLocalStorageLifecycle(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	st, err := NewLocal(root)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	if err := st.Healthy(ctx); err != nil {
		t.Fatalf("Healthy: %v", err)
	}

	key := uuid.NewString()
	payload := bytes.Repeat([]byte("bonjour-cloud-"), 2048)
	wantHash := sha256.Sum256(payload)

	res, err := st.Put(ctx, key, bytes.NewReader(payload), int64(len(payload)+100))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if res.Size != int64(len(payload)) || res.SHA256 != hex.EncodeToString(wantHash[:]) {
		t.Fatalf("unexpected PutResult: %+v", res)
	}

	// Lecture + Seek (support Range HTTP)
	rc, info, err := st.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if info.Size != int64(len(payload)) {
		t.Fatalf("unexpected info.Size: %d", info.Size)
	}
	if _, err := rc.Seek(8, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	part, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(part, payload[8:]) {
		t.Fatalf("seek/read mismatch (err=%v)", err)
	}

	if err := st.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, _, err := st.Get(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after Delete, got %v", err)
	}
}

func TestLocalStorageRejectsTraversalAndOversize(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	st, err := NewLocal(root)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}

	for _, bad := range []string{"", "../etc/passwd", "a/b", "not-a-uuid", strings.ToUpper(uuid.NewString())} {
		if _, err := st.Put(ctx, bad, strings.NewReader("x"), 100); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("key %q: expected ErrInvalidKey, got %v", bad, err)
		}
		if _, _, err := st.Get(ctx, bad); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("Get %q: expected ErrInvalidKey, got %v", bad, err)
		}
	}

	// Fichier trop gros : refusé + aucun fichier temporaire laissé sur le disque
	key := uuid.NewString()
	if _, err := st.Put(ctx, key, bytes.NewReader(make([]byte, 200)), 100); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	var leftovers []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			leftovers = append(leftovers, p)
		}
		return nil
	})
	if len(leftovers) != 0 {
		t.Fatalf("expected zero leftover temp files, got %v", leftovers)
	}
}
