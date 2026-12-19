package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// LocalStorage stocke les fichiers par UUID en deux niveaux de sous-dossiers (<root>/<aa>/<bb>/<uuid>).
type LocalStorage struct {
	root string
}

func NewLocal(root string) (*LocalStorage, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("chemin stockage invalide : %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("création dossier stockage : %w", err)
	}
	return &LocalStorage{root: abs}, nil
}

func (s *LocalStorage) pathFor(key string) (string, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	return filepath.Join(s.root, key[0:2], key[2:4], key), nil
}

func (s *LocalStorage) Put(ctx context.Context, key string, r io.Reader, maxBytes int64) (PutResult, error) {
	dst, err := s.pathFor(key)
	if err != nil {
		return PutResult{}, err
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return PutResult{}, fmt.Errorf("création sous-dossier stockage : %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return PutResult{}, fmt.Errorf("création fichier temporaire : %w", err)
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		return PutResult{}, err
	}

	// Lecture bornée en streaming pur : jamais le fichier entier en mémoire.
	var src io.Reader = &ctxReader{ctx: ctx, r: r}
	if maxBytes > 0 {
		src = io.LimitReader(src, maxBytes+1)
	}
	hasher := sha256.New()
	written, err := io.Copy(tmp, io.TeeReader(src, hasher))
	if err != nil {
		return PutResult{}, err
	}
	if maxBytes > 0 && written > maxBytes {
		return PutResult{}, ErrTooLarge
	}
	if err := tmp.Sync(); err != nil {
		return PutResult{}, err
	}
	if err := tmp.Close(); err != nil {
		return PutResult{}, err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return PutResult{}, err
	}
	success = true
	return PutResult{
		Size:   written,
		SHA256: hex.EncodeToString(hasher.Sum(nil)),
	}, nil
}

func (s *LocalStorage) Get(_ context.Context, key string) (io.ReadSeekCloser, FileInfo, error) {
	p, err := s.pathFor(key)
	if err != nil {
		return nil, FileInfo{}, err
	}
	f, err := os.Open(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, FileInfo{}, ErrNotFound
		}
		return nil, FileInfo{}, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, FileInfo{}, err
	}
	return f, FileInfo{Size: st.Size(), ModTime: st.ModTime()}, nil
}

func (s *LocalStorage) Stat(_ context.Context, key string) (FileInfo, error) {
	p, err := s.pathFor(key)
	if err != nil {
		return FileInfo{}, err
	}
	st, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return FileInfo{}, ErrNotFound
		}
		return FileInfo{}, err
	}
	return FileInfo{Size: st.Size(), ModTime: st.ModTime()}, nil
}

func (s *LocalStorage) Delete(_ context.Context, key string) error {
	p, err := s.pathFor(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *LocalStorage) Healthy(_ context.Context) error {
	st, err := os.Stat(s.root)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("le chemin de stockage n'est pas un dossier")
	}
	return nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
