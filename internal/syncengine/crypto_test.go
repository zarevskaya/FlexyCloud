package syncengine

import (
	"bytes"
	"crypto/rand"
	"io"
	"testing"
)

func TestEncryptDecryptStreamAndSize(t *testing.T) {
	salt, err := NewSalt()
	if err != nil {
		t.Fatalf("NewSalt: %v", err)
	}
	key, err := DeriveKey("mon-super-mot-de-passe", salt)
	if err != nil {
		t.Fatalf("DeriveKey: %v", err)
	}

	sizes := []int{0, 1, 17, fxcChunkSize - 1, fxcChunkSize, fxcChunkSize + 1, 200*1024 + 37}
	for _, sz := range sizes {
		plain := make([]byte, sz)
		if _, err := rand.Read(plain); err != nil {
			t.Fatal(err)
		}
		er, err := NewEncryptReader(bytes.NewReader(plain), key)
		if err != nil {
			t.Fatalf("size %d NewEncryptReader: %v", sz, err)
		}
		ct, err := io.ReadAll(er)
		if err != nil {
			t.Fatalf("size %d read ct: %v", sz, err)
		}
		if int64(len(ct)) != EncryptedSize(int64(sz)) {
			t.Fatalf("size %d: got encrypted len %d, want %d", sz, len(ct), EncryptedSize(int64(sz)))
		}
		dr, err := NewDecryptReader(bytes.NewReader(ct), key)
		if err != nil {
			t.Fatalf("size %d NewDecryptReader: %v", sz, err)
		}
		got, err := io.ReadAll(dr)
		if err != nil {
			t.Fatalf("size %d read pt: %v", sz, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("size %d: decrypted payload mismatch", sz)
		}
	}

	// Mauvaise clé détectée
	er, _ := NewEncryptReader(bytes.NewReader([]byte("secret data")), key)
	ct, _ := io.ReadAll(er)
	wrongKey, _ := DeriveKey("autre-mot-de-passe", salt)
	dr, _ := NewDecryptReader(bytes.NewReader(ct), wrongKey)
	if _, err := io.ReadAll(dr); err == nil {
		t.Fatal("expected error with wrong key")
	}
}

func TestEncodeDecodeRemotePath(t *testing.T) {
	salt, _ := NewSalt()
	key, _ := DeriveKey("motdepasse123", salt)

	// Mode content
	encC, err := EncodeRemotePath("content", key, "docs/facture 2026.pdf")
	if err != nil || encC != "docs/facture 2026.pdf.fxc" {
		t.Fatalf("content encode: got %q err=%v", encC, err)
	}
	decC, ok, err := DecodeRemotePath("content", key, encC)
	if err != nil || !ok || decC != "docs/facture 2026.pdf" {
		t.Fatalf("content decode: got %q ok=%v err=%v", decC, ok, err)
	}

	// Mode full (déterministe + réversible)
	encF1, err := EncodeRemotePath("full", key, "docs/secret/budget.xlsx")
	if err != nil {
		t.Fatalf("full encode: %v", err)
	}
	encF2, _ := EncodeRemotePath("full", key, "docs/secret/budget.xlsx")
	if encF1 != encF2 {
		t.Fatalf("expected deterministic path encoding: %q vs %q", encF1, encF2)
	}
	decF, ok, err := DecodeRemotePath("full", key, encF1)
	if err != nil || !ok || decF != "docs/secret/budget.xlsx" {
		t.Fatalf("full decode: got %q ok=%v err=%v", decF, ok, err)
	}
	// Fichier non chiffré ignoré proprement
	if _, ok, _ := DecodeRemotePath("full", key, "readme.txt"); ok {
		t.Fatal("expected plain file to be ignored in full encrypt mode")
	}
}
