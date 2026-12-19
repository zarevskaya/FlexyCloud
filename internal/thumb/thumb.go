package thumb

import (
	"context"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	MaxEdge       = 400
	MaxSourceSize = 50 << 20 // 50 Mo max pour génération de miniature
	MaxDim        = 12000    // anti image-bomb
	MaxPixels     = 50_000_000
	jpegQuality   = 82
)

var (
	ErrUnsupported = errors.New("format d'image non pris en charge pour les miniatures")
	ErrTooLarge    = errors.New("image trop grande pour la génération de miniature")
	ErrInvalidKey  = errors.New("clé de miniature invalide")
)

var supportedMIMEs = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

// SupportedMIME indique si le type MIME peut produire une miniature serveur.
func SupportedMIME(mimeType string) bool {
	return supportedMIMEs[strings.ToLower(strings.TrimSpace(mimeType))]
}

// Cache gère la génération et la mise en cache disque des miniatures JPEG.
type Cache struct {
	dir string
	sem chan struct{}
}

func NewCache(dir string) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Cache{
		dir: dir,
		sem: make(chan struct{}, 3), // limite la concurrence CPU/RAM
	}, nil
}

func (c *Cache) pathFor(key string) (string, error) {
	u, err := uuid.Parse(key)
	if err != nil {
		return "", ErrInvalidKey
	}
	canon := u.String()
	return filepath.Join(c.dir, canon[0:2], canon[2:4], canon+".jpg"), nil
}

// Delete supprime la miniature en cache associée à une clé de stockage (silencieux si absente).
func (c *Cache) Delete(key string) {
	p, err := c.pathFor(key)
	if err != nil {
		return
	}
	_ = os.Remove(p)
}

// GetOrGenerate renvoie les octets JPEG de la miniature (depuis le cache ou générée à la volée).
func (c *Cache) GetOrGenerate(ctx context.Context, key string, openSrc func() (io.ReadSeekCloser, int64, error)) ([]byte, error) {
	p, err := c.pathFor(key)
	if err != nil {
		return nil, err
	}
	if data, err := os.ReadFile(p); err == nil && len(data) > 0 {
		return data, nil
	}

	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Re-vérifie le cache au cas où une requête concurrente vient de la générer
	if data, err := os.ReadFile(p); err == nil && len(data) > 0 {
		return data, nil
	}

	rc, size, err := openSrc()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	if size > MaxSourceSize {
		return nil, ErrTooLarge
	}

	// 1. Lecture de l'en-tête uniquement (protection anti decompression-bomb)
	cfg, _, err := image.DecodeConfig(rc)
	if err != nil {
		return nil, ErrUnsupported
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxDim || cfg.Height > MaxDim || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, ErrTooLarge
	}
	if _, err := rc.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	// 2. Décodage complet + redimensionnement BiLinear haute qualité
	src, _, err := image.Decode(rc)
	if err != nil {
		return nil, ErrUnsupported
	}
	dstW, dstH := fitBounds(cfg.Width, cfg.Height, MaxEdge)
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

	// 3. Écriture atomique sur disque
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".thumb-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	encErr := jpeg.Encode(tmp, dst, &jpeg.Options{Quality: jpegQuality})
	closeErr := tmp.Close()
	if encErr != nil || closeErr != nil {
		_ = os.Remove(tmpName)
		if encErr != nil {
			return nil, encErr
		}
		return nil, closeErr
	}
	if err := os.Rename(tmpName, p); err != nil {
		_ = os.Remove(tmpName)
		return nil, err
	}
	return os.ReadFile(p)
}

func fitBounds(w, h, maxEdge int) (int, int) {
	if w <= maxEdge && h <= maxEdge {
		return w, h
	}
	if w >= h {
		nh := (h * maxEdge) / w
		if nh < 1 {
			nh = 1
		}
		return maxEdge, nh
	}
	nw := (w * maxEdge) / h
	if nw < 1 {
		nw = 1
	}
	return nw, maxEdge
}
