package thumb

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"

	"github.com/google/uuid"
)

type nopReadSeekCloser struct {
	*bytes.Reader
}

func (nopReadSeekCloser) Close() error { return nil }

func TestGenerateCacheAndDelete(t *testing.T) {
	cache, err := NewCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewCache: %v", err)
	}

	// Crée une image PNG 800x400 en mémoire
	img := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	raw := buf.Bytes()

	key := uuid.NewString()
	calls := 0
	openFn := func() (io.ReadSeekCloser, int64, error) {
		calls++
		return nopReadSeekCloser{bytes.NewReader(raw)}, int64(len(raw)), nil
	}

	// 1er appel : génère et met en cache
	out1, err := cache.GetOrGenerate(context.Background(), key, openFn)
	if err != nil {
		t.Fatalf("GetOrGenerate #1: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 source read, got %d", calls)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out1))
	if err != nil {
		t.Fatalf("jpeg.DecodeConfig: %v", err)
	}
	if cfg.Width != MaxEdge || cfg.Height != MaxEdge/2 {
		t.Fatalf("thumb dims = %dx%d, want %dx%d", cfg.Width, cfg.Height, MaxEdge, MaxEdge/2)
	}

	// 2e appel : servi depuis le cache sans ré-ouvrir la source
	out2, err := cache.GetOrGenerate(context.Background(), key, openFn)
	if err != nil {
		t.Fatalf("GetOrGenerate #2: %v", err)
	}
	if calls != 1 || !bytes.Equal(out1, out2) {
		t.Fatalf("expected cached hit, calls=%d", calls)
	}

	// Suppression du cache + invalidation
	cache.Delete(key)
	if _, err := cache.GetOrGenerate(context.Background(), key, openFn); err != nil {
		t.Fatalf("GetOrGenerate after delete: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected regeneration after Delete, calls=%d", calls)
	}
}

func TestRejectInvalidKeyAndOversize(t *testing.T) {
	cache, err := NewCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewCache: %v", err)
	}
	if _, err := cache.GetOrGenerate(context.Background(), "../evil", nil); err != ErrInvalidKey {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
	_, err = cache.GetOrGenerate(context.Background(), uuid.NewString(), func() (io.ReadSeekCloser, int64, error) {
		return nopReadSeekCloser{bytes.NewReader(nil)}, MaxSourceSize + 1, nil
	})
	if err != ErrTooLarge {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
}
