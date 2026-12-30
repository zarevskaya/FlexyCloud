package syncengine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"sync"

	"cloud/internal/s3mount"
	"cloud/internal/sftpmount"
	"cloud/internal/webdavmount"
)

// RemoteEntry représente un fichier présent sur la cible distante (S3, SFTP ou WebDAV).
type RemoteEntry struct {
	RelPath string // chemin relatif au basePath de la tâche (sans slash initial)
	Size    int64
	ModTime int64 // timestamp Unix en secondes
	ETag    string
}

// RemoteTarget abstrait un montage distant (S3, SFTP ou WebDAV) pour le moteur de synchronisation.
type RemoteTarget interface {
	ListRecursive(ctx context.Context, basePath string) ([]RemoteEntry, error)
	Get(ctx context.Context, basePath, relPath string) (io.ReadCloser, error)
	Put(ctx context.Context, basePath, relPath string, r io.Reader, size int64) error
	Delete(ctx context.Context, basePath, relPath string) error
	Close() error
}

func joinRemote(basePath, relPath string) string {
	b := strings.Trim(strings.ReplaceAll(basePath, "\\", "/"), "/")
	r := strings.Trim(strings.ReplaceAll(relPath, "\\", "/"), "/")
	if b == "" {
		return r
	}
	if r == "" {
		return b
	}
	return b + "/" + r
}

func trimBase(basePath, fullPath string) string {
	b := strings.Trim(strings.ReplaceAll(basePath, "\\", "/"), "/")
	f := strings.Trim(strings.ReplaceAll(fullPath, "\\", "/"), "/")
	if b == "" {
		return f
	}
	if f == b {
		return ""
	}
	return strings.TrimPrefix(f, b+"/")
}

// --- Adaptateur S3 ---

type S3Target struct {
	client *s3mount.Client
}

func NewS3Target(c *s3mount.Client) *S3Target {
	return &S3Target{client: c}
}

func (t *S3Target) ListRecursive(ctx context.Context, basePath string) ([]RemoteEntry, error) {
	base := strings.Trim(basePath, "/")
	prefix := base
	if prefix != "" {
		prefix += "/"
	}
	objs, err := t.client.ListAll(ctx, prefix)
	if err != nil {
		return nil, err
	}
	out := make([]RemoteEntry, 0, len(objs))
	for _, f := range objs {
		rel := trimBase(basePath, f.Key)
		if rel == "" {
			continue
		}
		out = append(out, RemoteEntry{
			RelPath: rel,
			Size:    f.Size,
			ModTime: f.LastModified,
			ETag:    strings.Trim(f.ETag, `"`),
		})
	}
	return out, nil
}

func (t *S3Target) Get(ctx context.Context, basePath, relPath string) (io.ReadCloser, error) {
	resp, err := t.client.GetObject(ctx, joinRemote(basePath, relPath), "", "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("lecture S3 échouée (HTTP %d)", resp.StatusCode)
	}
	return resp.Body, nil
}

func (t *S3Target) Put(ctx context.Context, basePath, relPath string, r io.Reader, size int64) error {
	return t.client.PutObject(ctx, joinRemote(basePath, relPath), r, size, "application/octet-stream")
}

func (t *S3Target) Delete(ctx context.Context, basePath, relPath string) error {
	return t.client.DeleteObject(ctx, joinRemote(basePath, relPath))
}

func (t *S3Target) Close() error { return nil }

// --- Adaptateur SFTP ---

type SFTPTarget struct {
	client  *sftpmount.Client
	mkdirMu sync.Mutex
}

func NewSFTPTarget(c *sftpmount.Client) *SFTPTarget {
	return &SFTPTarget{client: c}
}

func (t *SFTPTarget) ListRecursive(ctx context.Context, basePath string) ([]RemoteEntry, error) {
	var out []RemoteEntry
	base := strings.Trim(basePath, "/")
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if ctx.Err() != nil || depth > 24 {
			return ctx.Err()
		}
		entries, err := t.client.List(dir)
		if err != nil {
			// Si le sous-dossier cible n'existe pas encore, on le considère simplement vide
			// (toute autre erreur réseau/auth/timeout doit remonter pour éviter une suppression miroir).
			if depth == 0 && base != "" && errors.Is(err, sftpmount.ErrNotFound) {
				return nil
			}
			return err
		}
		for _, e := range entries {
			if e.Name == "." || e.Name == ".." {
				continue
			}
			child := joinRemote(dir, e.Name)
			if e.IsDir {
				if err := walk(child, depth+1); err != nil {
					return err
				}
			} else {
				rel := trimBase(base, child)
				if rel == "" {
					continue
				}
				out = append(out, RemoteEntry{
					RelPath: rel,
					Size:    e.Size,
					ModTime: e.ModTime,
				})
			}
		}
		return nil
	}
	if err := walk(base, 0); err != nil {
		return nil, err
	}
	return out, nil
}

func (t *SFTPTarget) ensureParents(fullPath string) {
	t.mkdirMu.Lock()
	defer t.mkdirMu.Unlock()
	dir := path.Dir(strings.Trim(fullPath, "/"))
	if dir == "." || dir == "" {
		return
	}
	parts := strings.Split(dir, "/")
	cur := ""
	for _, seg := range parts {
		if seg == "" {
			continue
		}
		_, _ = t.client.Mkdir(cur, seg)
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}
	}
}

func (t *SFTPTarget) Get(_ context.Context, basePath, relPath string) (io.ReadCloser, error) {
	rc, _, err := t.client.OpenRead(joinRemote(basePath, relPath), 0, -1)
	return rc, err
}

func (t *SFTPTarget) Put(_ context.Context, basePath, relPath string, r io.Reader, size int64) error {
	full := joinRemote(basePath, relPath)
	t.ensureParents(full)
	maxBytes := size + 1024*1024
	if size <= 0 {
		maxBytes = 10 << 30
	}
	_, err := t.client.PutStream(full, r, maxBytes)
	return err
}

func (t *SFTPTarget) Delete(_ context.Context, basePath, relPath string) error {
	return t.client.RemoveFile(joinRemote(basePath, relPath))
}

func (t *SFTPTarget) Close() error {
	if t.client != nil {
		return t.client.Close()
	}
	return nil
}

// --- Adaptateur WebDAV ---

type WebDAVTarget struct {
	client  *webdavmount.Client
	mkdirMu sync.Mutex
}

func NewWebDAVTarget(c *webdavmount.Client) *WebDAVTarget {
	return &WebDAVTarget{client: c}
}

func (t *WebDAVTarget) ListRecursive(ctx context.Context, basePath string) ([]RemoteEntry, error) {
	var out []RemoteEntry
	base := strings.Trim(basePath, "/")
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if ctx.Err() != nil || depth > 24 {
			return ctx.Err()
		}
		res, err := t.client.List(ctx, dir)
		if err != nil {
			if depth == 0 && base != "" && errors.Is(err, webdavmount.ErrNotFound) {
				return nil
			}
			return err
		}
		for _, e := range res.Entries {
			child := strings.Trim(e.Path, "/")
			if child == "" || child == dir {
				continue
			}
			if e.IsDir {
				if err := walk(child, depth+1); err != nil {
					return err
				}
			} else {
				rel := trimBase(base, child)
				if rel == "" {
					continue
				}
				out = append(out, RemoteEntry{
					RelPath: rel,
					Size:    e.Size,
					ModTime: e.ModTime,
				})
			}
		}
		return nil
	}
	if err := walk(base, 0); err != nil {
		return nil, err
	}
	return out, nil
}

func (t *WebDAVTarget) ensureParents(ctx context.Context, fullPath string) {
	t.mkdirMu.Lock()
	defer t.mkdirMu.Unlock()
	dir := path.Dir(strings.Trim(fullPath, "/"))
	if dir == "." || dir == "" {
		return
	}
	parts := strings.Split(dir, "/")
	cur := ""
	for _, seg := range parts {
		if seg == "" {
			continue
		}
		_, _ = t.client.Mkdir(ctx, cur, seg)
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}
	}
}

func (t *WebDAVTarget) Get(ctx context.Context, basePath, relPath string) (io.ReadCloser, error) {
	resp, err := t.client.Get(ctx, joinRemote(basePath, relPath), "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("lecture WebDAV échouée (HTTP %d)", resp.StatusCode)
	}
	return resp.Body, nil
}

func (t *WebDAVTarget) Put(ctx context.Context, basePath, relPath string, r io.Reader, size int64) error {
	full := joinRemote(basePath, relPath)
	t.ensureParents(ctx, full)
	return t.client.Put(ctx, full, r, size, "application/octet-stream")
}

func (t *WebDAVTarget) Delete(ctx context.Context, basePath, relPath string) error {
	return t.client.Delete(ctx, joinRemote(basePath, relPath), false)
}

func (t *WebDAVTarget) Close() error { return nil }
