package syncengine

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	fxcMagicV1    = "FXC1"
	fxcMagicV2    = "FXC2"
	fxcMagic      = fxcMagicV2
	fxcHeaderSize = 4 + 12 // magic + 12-byte base nonce
	fxcChunkSize  = 64 * 1024
	fxcTagSize    = 16
	fxcContentExt = ".fxc"
	fxcNameExt    = ".fxcn"
)

var (
	ErrInvalidCiphertext = errors.New("flux chiffré FXC1 invalide ou corrompu")
	ErrWrongKey          = errors.New("déchiffrement échoué (clé incorrecte ou fichier altéré)")
)

// NewSalt génère un sel aléatoire de 16 octets encodé en hexadécimal.
func NewSalt() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// DeriveKey dérive une clé AES-256 à partir d'un mot de passe et d'un sel hexadécimal via Argon2id.
func DeriveKey(password, saltHex string) ([]byte, error) {
	if len(password) < 6 {
		return nil, errors.New("le mot de passe de chiffrement doit contenir au moins 6 caractères")
	}
	salt, err := hex.DecodeString(strings.TrimSpace(saltHex))
	if err != nil || len(salt) < 8 {
		return nil, errors.New("sel de chiffrement invalide")
	}
	return argon2.IDKey([]byte(password), salt, 2, 64*1024, 2, 32), nil
}

// EncryptedSize calcule la taille exacte du flux FXC1 pour un fichier clair de plainSize octets.
func EncryptedSize(plainSize int64) int64 {
	if plainSize <= 0 {
		// Un bloc vide authentifié pour les fichiers de 0 octet
		return int64(fxcHeaderSize + 4 + fxcTagSize)
	}
	fullChunks := plainSize / fxcChunkSize
	rem := plainSize % fxcChunkSize
	total := int64(fxcHeaderSize) + fullChunks*int64(4+fxcChunkSize+fxcTagSize)
	if rem > 0 {
		total += int64(4) + rem + int64(fxcTagSize)
	}
	return total
}

func chunkNonce(baseNonce []byte, idx uint64) []byte {
	n := make([]byte, 12)
	copy(n, baseNonce)
	var idxBuf [8]byte
	binary.BigEndian.PutUint64(idxBuf[:], idx)
	for i := 0; i < 8; i++ {
		n[4+i] ^= idxBuf[i]
	}
	return n
}

func chunkAAD(version int, idx uint64, final bool) []byte {
	if version == 1 {
		var aad [12]byte
		copy(aad[:4], fxcMagicV1)
		binary.BigEndian.PutUint64(aad[4:], idx)
		return aad[:]
	}
	var aad [13]byte
	copy(aad[:4], fxcMagicV2)
	binary.BigEndian.PutUint64(aad[4:12], idx)
	if final {
		aad[12] = 1
	}
	return aad[:]
}

// EncryptReader chiffre un flux en streaming par blocs de 64 KiB en AES-256-GCM (format FXC2 avec fin authentifiée).
type EncryptReader struct {
	src        io.Reader
	gcm        cipher.AEAD
	baseNonce  []byte
	chunkIdx   uint64
	buf        bytes.Buffer
	plainBuf   []byte
	pending    byte
	hasPending bool
	eof        bool
	emitted0   bool
}

func NewEncryptReader(src io.Reader, key []byte) (*EncryptReader, error) {
	if len(key) != 32 {
		return nil, errors.New("clé AES-256 invalide")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	baseNonce := make([]byte, 12)
	if _, err := rand.Read(baseNonce); err != nil {
		return nil, err
	}
	er := &EncryptReader{
		src:       src,
		gcm:       gcm,
		baseNonce: baseNonce,
		plainBuf:  make([]byte, fxcChunkSize),
	}
	er.buf.WriteString(fxcMagic)
	er.buf.Write(baseNonce)
	return er, nil
}

func (r *EncryptReader) Read(p []byte) (int, error) {
	if r.buf.Len() > 0 {
		return r.buf.Read(p)
	}
	if r.eof {
		return 0, io.EOF
	}
	offset := 0
	if r.hasPending {
		r.plainBuf[0] = r.pending
		r.hasPending = false
		offset = 1
	}
	nRead, err := io.ReadFull(r.src, r.plainBuf[offset:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, err
	}
	n := offset + nRead
	if n == 0 {
		r.eof = true
		if r.chunkIdx == 0 && !r.emitted0 {
			// Fichier vide : émet 1 bloc vide authentifié marqué final
			r.emitted0 = true
			r.emitChunk(nil, true)
			return r.buf.Read(p)
		}
		return 0, io.EOF
	}
	isFinal := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
	if !isFinal && n == len(r.plainBuf) {
		var peek [1]byte
		pn, perr := io.ReadFull(r.src, peek[:])
		if pn == 1 {
			r.pending = peek[0]
			r.hasPending = true
		} else if errors.Is(perr, io.EOF) {
			isFinal = true
		} else if perr != nil {
			return 0, perr
		}
	}
	if isFinal {
		r.eof = true
	}
	r.emitChunk(r.plainBuf[:n], isFinal)
	return r.buf.Read(p)
}

func (r *EncryptReader) emitChunk(plain []byte, final bool) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(plain)))
	ct := r.gcm.Seal(nil, chunkNonce(r.baseNonce, r.chunkIdx), plain, chunkAAD(2, r.chunkIdx, final))
	r.buf.Write(lenBuf[:])
	r.buf.Write(ct)
	r.chunkIdx++
}

// DecryptReader déchiffre un flux FXC1 ou FXC2 en streaming par blocs de 64 KiB.
type DecryptReader struct {
	src        io.Reader
	gcm        cipher.AEAD
	baseNonce  []byte
	headerRead bool
	version    int
	sawFinal   bool
	chunkIdx   uint64
	buf        bytes.Buffer
	eof        bool
}

func NewDecryptReader(src io.Reader, key []byte) (*DecryptReader, error) {
	if len(key) != 32 {
		return nil, errors.New("clé AES-256 invalide")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &DecryptReader{
		src:       src,
		gcm:       gcm,
		baseNonce: make([]byte, 12),
	}, nil
}

func (r *DecryptReader) Read(p []byte) (int, error) {
	for r.buf.Len() == 0 {
		if r.eof {
			return 0, io.EOF
		}
		if !r.headerRead {
			hdr := make([]byte, fxcHeaderSize)
			if _, err := io.ReadFull(r.src, hdr); err != nil {
				return 0, ErrInvalidCiphertext
			}
			switch string(hdr[:4]) {
			case fxcMagicV1:
				r.version = 1
			case fxcMagicV2:
				r.version = 2
			default:
				return 0, ErrInvalidCiphertext
			}
			copy(r.baseNonce, hdr[4:])
			r.headerRead = true
		}
		var lenBuf [4]byte
		_, err := io.ReadFull(r.src, lenBuf[:])
		if errors.Is(err, io.EOF) {
			if r.chunkIdx == 0 || (r.version == 2 && !r.sawFinal) {
				return 0, ErrInvalidCiphertext
			}
			r.eof = true
			return 0, io.EOF
		}
		if err != nil {
			return 0, ErrInvalidCiphertext
		}
		if r.sawFinal {
			// Données excédentaires après le bloc final authentifié
			return 0, ErrInvalidCiphertext
		}
		plainLen := binary.BigEndian.Uint32(lenBuf[:])
		if plainLen > fxcChunkSize {
			return 0, ErrInvalidCiphertext
		}
		ct := make([]byte, int(plainLen)+fxcTagSize)
		if _, err := io.ReadFull(r.src, ct); err != nil {
			return 0, ErrInvalidCiphertext
		}
		nonce := chunkNonce(r.baseNonce, r.chunkIdx)
		var plain []byte
		if r.version == 1 {
			plain, err = r.gcm.Open(nil, nonce, ct, chunkAAD(1, r.chunkIdx, false))
			if err != nil {
				return 0, ErrWrongKey
			}
		} else {
			plain, err = r.gcm.Open(nil, nonce, ct, chunkAAD(2, r.chunkIdx, false))
			if err != nil {
				plain, err = r.gcm.Open(nil, nonce, ct, chunkAAD(2, r.chunkIdx, true))
				if err != nil {
					return 0, ErrWrongKey
				}
				r.sawFinal = true
			}
		}
		r.chunkIdx++
		if len(plain) == 0 {
			// Fichier vide légitime
			if r.version == 2 && !r.sawFinal {
				return 0, ErrInvalidCiphertext
			}
			r.eof = true
			return 0, io.EOF
		}
		r.buf.Write(plain)
	}
	return r.buf.Read(p)
}

// --- Chiffrement déterministe authentifié des chemins (mode "full") ---

func deriveNameKey(key []byte) []byte {
	h := sha256.New()
	h.Write([]byte("fxc-name-key-v1:"))
	h.Write(key)
	return h.Sum(nil)
}

func encryptSegment(nameKey []byte, segment string) (string, error) {
	block, err := aes.NewCipher(nameKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	// Nonce déterministe = 12 premiers octets de HMAC-SHA256(nameKey, segment)
	mac := hmac.New(sha256.New, nameKey)
	mac.Write([]byte("fxc-seg-v1:"))
	mac.Write([]byte(segment))
	nonce := mac.Sum(nil)[:12]
	ct := gcm.Seal(nil, nonce, []byte(segment), []byte("fxc-seg-v1"))
	out := make([]byte, 12+len(ct))
	copy(out[:12], nonce)
	copy(out[12:], ct)
	return base64.RawURLEncoding.EncodeToString(out), nil
}

func decryptSegment(nameKey []byte, encoded string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) < 12+fxcTagSize {
		return "", ErrInvalidCiphertext
	}
	block, err := aes.NewCipher(nameKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	pt, err := gcm.Open(nil, raw[:12], raw[12:], []byte("fxc-seg-v1"))
	if err != nil {
		return "", ErrWrongKey
	}
	return string(pt), nil
}

// EncodeRemotePath transforme un chemin logique relatif (ex: "docs/facture.pdf")
// en chemin distant selon le mode de chiffrement ("none", "content", "full").
func EncodeRemotePath(mode string, key []byte, relPath string) (string, error) {
	relPath = strings.Trim(strings.ReplaceAll(relPath, "\\", "/"), "/")
	if relPath == "" {
		return "", errors.New("chemin relatif vide")
	}
	switch mode {
	case "", "none":
		return relPath, nil
	case "content":
		return relPath + fxcContentExt, nil
	case "full":
		nameKey := deriveNameKey(key)
		segs := strings.Split(relPath, "/")
		out := make([]string, len(segs))
		for i, seg := range segs {
			enc, err := encryptSegment(nameKey, seg)
			if err != nil {
				return "", err
			}
			if i == len(segs)-1 {
				enc += fxcNameExt
			}
			out[i] = enc
		}
		return strings.Join(out, "/"), nil
	default:
		return "", fmt.Errorf("mode de chiffrement inconnu : %s", mode)
	}
}

// DecodeRemotePath retrouve le chemin logique clair à partir d'un chemin distant.
// Retourne (plainRelPath, matched, err). Si matched==false, le fichier distant
// ne correspond pas au format attendu pour ce mode (ignoré sans erreur).
func DecodeRemotePath(mode string, key []byte, remoteRelPath string) (string, bool, error) {
	remoteRelPath = strings.Trim(strings.ReplaceAll(remoteRelPath, "\\", "/"), "/")
	if remoteRelPath == "" {
		return "", false, nil
	}
	switch mode {
	case "", "none":
		return remoteRelPath, true, nil
	case "content":
		if !strings.HasSuffix(remoteRelPath, fxcContentExt) {
			return "", false, nil
		}
		return strings.TrimSuffix(remoteRelPath, fxcContentExt), true, nil
	case "full":
		if !strings.HasSuffix(remoteRelPath, fxcNameExt) {
			return "", false, nil
		}
		nameKey := deriveNameKey(key)
		segs := strings.Split(remoteRelPath, "/")
		out := make([]string, len(segs))
		for i, seg := range segs {
			if i == len(segs)-1 {
				seg = strings.TrimSuffix(seg, fxcNameExt)
			}
			dec, err := decryptSegment(nameKey, seg)
			if err != nil {
				return "", false, nil
			}
			out[i] = dec
		}
		return strings.Join(out, "/"), true, nil
	default:
		return "", false, fmt.Errorf("mode de chiffrement inconnu : %s", mode)
	}
}
