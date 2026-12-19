package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
)

const appPassAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// GenerateAppPassword crée un mot de passe d'application aléatoire à haute entropie (~187 bits),
// son préfixe d'identification visible et son empreinte SHA-256 salée (sel aléatoire 128 bits).
func GenerateAppPassword() (plain string, prefix string, secretHash string, err error) {
	const tokenLen = 32
	buf := make([]byte, tokenLen)
	maxIdx := big.NewInt(int64(len(appPassAlphabet)))
	for i := 0; i < tokenLen; i++ {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", "", "", fmt.Errorf("génération aléatoire: %w", err)
		}
		buf[i] = appPassAlphabet[n.Int64()]
	}
	plain = "cld_" + string(buf)
	prefix = plain[:12]

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", "", fmt.Errorf("génération sel: %w", err)
	}
	sum := hashAppPasswordWithSalt(salt, plain)
	secretHash = hex.EncodeToString(salt) + ":" + hex.EncodeToString(sum[:])
	return plain, prefix, secretHash, nil
}

func hashAppPasswordWithSalt(salt []byte, plain string) [32]byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(":"))
	h.Write([]byte(plain))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// VerifyAppPassword vérifie un mot de passe d'application en temps constant.
func VerifyAppPassword(plain, storedHash string) bool {
	if plain == "" || storedHash == "" {
		return false
	}
	parts := strings.SplitN(storedHash, ":", 2)
	if len(parts) != 2 {
		return false
	}
	salt, err := hex.DecodeString(parts[0])
	if err != nil || len(salt) < 8 {
		return false
	}
	expected, err := hex.DecodeString(parts[1])
	if err != nil || len(expected) != sha256.Size {
		return false
	}
	actual := hashAppPasswordWithSalt(salt, plain)
	return subtle.ConstantTimeCompare(actual[:], expected) == 1
}
