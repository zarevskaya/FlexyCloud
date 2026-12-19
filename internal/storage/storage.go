package storage

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidKey = errors.New("clé de stockage invalide")
	ErrNotFound   = errors.New("objet introuvable dans le stockage")
	ErrTooLarge   = errors.New("fichier trop volumineux")
)

type PutResult struct {
	Size   int64
	SHA256 string
}

type FileInfo struct {
	Size    int64
	ModTime time.Time
}

// StorageBackend abstrait le stockage binaire (disque local en V1, S3 / chiffré par la suite).
type StorageBackend interface {
	Put(ctx context.Context, key string, r io.Reader, maxBytes int64) (PutResult, error)
	Get(ctx context.Context, key string) (io.ReadSeekCloser, FileInfo, error)
	Delete(ctx context.Context, key string) error
	Stat(ctx context.Context, key string) (FileInfo, error)
	Healthy(ctx context.Context) error
}

// ValidateKey impose un UUID canonique en minuscules : aucune traversée de chemin n'est possible.
func ValidateKey(key string) error {
	id, err := uuid.Parse(key)
	if err != nil || id.String() != key {
		return ErrInvalidKey
	}
	return nil
}
