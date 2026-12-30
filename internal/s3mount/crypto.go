package s3mount

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SecretBox chiffre et déchiffre les clés secrètes S3 au repos en AES-256-GCM
// avec AAD lié à l'identifiant du montage (empêche l'échange de secrets entre lignes SQL).
type SecretBox struct {
	key []byte
}

// NewSecretBox charge ou crée une clé aléatoire 256 bits (0600) dans dataDir/.mount.key,
// ou dérive la clé depuis envMasterKey si définie.
func NewSecretBox(dataDir, envMasterKey string) (*SecretBox, error) {
	if s := strings.TrimSpace(envMasterKey); s != "" {
		sum := sha256.Sum256([]byte("cloud-s3-mount-key-v1:" + s))
		return &SecretBox{key: sum[:]}, nil
	}
	if dataDir == "" {
		// Fallback éphémère pour les tests sans DataDir
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return nil, err
		}
		return &SecretBox{key: k}, nil
	}
	keyPath := filepath.Join(dataDir, ".mount.key")
	raw, err := os.ReadFile(keyPath)
	if err == nil {
		key, decErr := base64.RawStdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if decErr != nil || len(key) != 32 {
			return nil, errors.New("clé de chiffrement .mount.key corrompue ou invalide (écrasement refusé pour protéger les secrets existants)")
		}
		return &SecretBox{key: key}, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("lecture clé de chiffrement montages: %w", err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("génération clé montages: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	tmp := keyPath + ".tmp"
	enc := base64.RawStdEncoding.EncodeToString(key) + "\n"
	if err := os.WriteFile(tmp, []byte(enc), 0o600); err != nil {
		return nil, fmt.Errorf("écriture clé montages: %w", err)
	}
	if err := os.Rename(tmp, keyPath); err != nil {
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("finalisation clé montages: %w", err)
	}
	return &SecretBox{key: key}, nil
}

func (b *SecretBox) Encrypt(mountID, plaintext string) (string, error) {
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plaintext), []byte("s3mount:"+mountID))
	return "v1:" + base64.RawStdEncoding.EncodeToString(nonce) + ":" + base64.RawStdEncoding.EncodeToString(ct), nil
}

func (b *SecretBox) Decrypt(mountID, encoded string) (string, error) {
	parts := strings.Split(encoded, ":")
	if len(parts) != 3 || parts[0] != "v1" {
		return "", errors.New("format de secret chiffré invalide")
	}
	nonce, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	ct, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(nonce) != gcm.NonceSize() {
		return "", errors.New("taille de nonce invalide")
	}
	pt, err := gcm.Open(nil, nonce, ct, []byte("s3mount:"+mountID))
	if err != nil {
		return "", errors.New("déchiffrement secret S3 échoué")
	}
	return string(pt), nil
}
