package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	totpPeriod    = 30
	recoveryAlph  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 32 caractères = 5 bits/car
	recoveryChars = 16                                 // 16 * 5 = 80 bits d'entropie
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret génère une clé secrète aléatoire de 160 bits encodée en Base32 sans padding.
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return totpEncoding.EncodeToString(b), nil
}

// BuildOTPAuthURL construit l'URI standard otpauth:// compatible Google Authenticator, Aegis, Bitwarden…
func BuildOTPAuthURL(issuer, username, secret string) string {
	label := url.PathEscape(issuer + ":" + username)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// ComputeTOTPCode calcule le code RFC 6238 à 6 chiffres pour un pas de temps donné.
func ComputeTOTPCode(secret string, step int64) (string, error) {
	key, err := totpEncoding.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))

	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	return fmt.Sprintf("%06d", code%1_000_000), nil
}

// ValidateTOTP vérifie un code TOTP à 6 chiffres avec tolérance de ±1 fenêtre (30 s) en temps constant.
func ValidateTOTP(secret, rawCode string, now time.Time) (int64, bool) {
	code := strings.ReplaceAll(strings.TrimSpace(rawCode), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	baseStep := now.Unix() / totpPeriod
	for _, delta := range []int64{0, -1, 1} {
		step := baseStep + delta
		expected, err := ComputeTOTPCode(secret, step)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// TOTPReplayGuard empêche la réutilisation d'un même code TOTP dans sa fenêtre de validité.
type TOTPReplayGuard struct {
	mu       sync.Mutex
	lastStep map[string]int64
}

func NewTOTPReplayGuard() *TOTPReplayGuard {
	return &TOTPReplayGuard{lastStep: make(map[string]int64)}
}

func (g *TOTPReplayGuard) Accept(userID string, step int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if prev, ok := g.lastStep[userID]; ok && step <= prev {
		return false
	}
	if len(g.lastStep) >= 10000 {
		cutoff := step - 4
		for k, v := range g.lastStep {
			if v < cutoff {
				delete(g.lastStep, k)
			}
		}
		if len(g.lastStep) >= 10000 {
			clear(g.lastStep)
		}
	}
	g.lastStep[userID] = step
	return true
}

/* ---------- Codes de secours (80 bits + SHA-256 salé) ---------- */

func normalizeRecoveryCode(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

func hashRecoveryCode(normalized string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = h.Write(salt)
	_, _ = h.Write([]byte(normalized))
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(h.Sum(nil)), nil
}

func verifyRecoveryHash(normalized, stored string) bool {
	saltHex, hashHex, ok := strings.Cut(stored, ":")
	if !ok {
		return false
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(hashHex)
	if err != nil {
		return false
	}
	h := sha256.New()
	_, _ = h.Write(salt)
	_, _ = h.Write([]byte(normalized))
	actual := h.Sum(nil)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// GenerateRecoveryCodes génère n codes de secours de 80 bits et leurs empreintes SHA-256 salées.
func GenerateRecoveryCodes(n int) (plain []string, hashes []string, err error) {
	plain = make([]string, 0, n)
	hashes = make([]string, 0, n)
	max := big.NewInt(int64(len(recoveryAlph)))
	for i := 0; i < n; i++ {
		var sb strings.Builder
		for j := 0; j < recoveryChars; j++ {
			idx, err := rand.Int(rand.Reader, max)
			if err != nil {
				return nil, nil, err
			}
			sb.WriteByte(recoveryAlph[idx.Int64()])
		}
		raw := sb.String()
		formatted := raw[0:4] + "-" + raw[4:8] + "-" + raw[8:12] + "-" + raw[12:16]
		h, err := hashRecoveryCode(raw)
		if err != nil {
			return nil, nil, err
		}
		plain = append(plain, formatted)
		hashes = append(hashes, h)
	}
	return plain, hashes, nil
}

// ConsumeRecoveryCode vérifie un code de secours et le retire de la liste s'il est valide.
func ConsumeRecoveryCode(input string, hashes []string) (remaining []string, ok bool) {
	norm := normalizeRecoveryCode(input)
	if len(norm) < 12 {
		return hashes, false
	}
	matchIdx := -1
	for i, h := range hashes {
		if verifyRecoveryHash(norm, h) {
			matchIdx = i
		}
	}
	if matchIdx < 0 {
		return hashes, false
	}
	out := make([]string, 0, len(hashes)-1)
	out = append(out, hashes[:matchIdx]...)
	out = append(out, hashes[matchIdx+1:]...)
	return out, true
}
