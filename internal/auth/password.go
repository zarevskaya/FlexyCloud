package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory        uint32 = 64 * 1024 // 64 MiB (recommandation OWASP)
	argonTime          uint32 = 2
	argonThreads       uint8  = 1
	argonKeyLen        uint32 = 32
	saltLen                   = 16
	maxArgonConcurrent        = 4 // Plafonne la RAM Argon2id à ~256 Mo même sous attaque distribuée
	argonWaitTimeout          = 3 * time.Second
)

var (
	argonSem        = make(chan struct{}, maxArgonConcurrent)
	ErrAuthBusy     = errors.New("serveur occupé, réessayez dans quelques instants")
)

// AcquireArgonSlot réserve un slot de calcul Argon2id pour plafonner la mémoire utilisée.
func AcquireArgonSlot() (func(), bool) {
	select {
	case argonSem <- struct{}{}:
		return func() { <-argonSem }, true
	default:
	}
	timer := time.NewTimer(argonWaitTimeout)
	defer timer.Stop()
	select {
	case argonSem <- struct{}{}:
		return func() { <-argonSem }, true
	case <-timer.C:
		return nil, false
	}
}

// HashPassword hache un mot de passe avec Argon2id au format standard PHC.
func HashPassword(password string) (string, error) {
	release, ok := AcquireArgonSlot()
	if !ok {
		return "", ErrAuthBusy
	}
	defer release()

	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword compare un mot de passe à une empreinte Argon2id PHC en temps constant.
func VerifyPassword(password, encoded string) bool {
	ok, _ := VerifyPasswordWithStatus(password, encoded)
	return ok
}

// VerifyPasswordWithStatus distingue un échec de mot de passe d'une saturation des slots Argon2id (busy=true).
func VerifyPasswordWithStatus(password, encoded string) (ok bool, busy bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, false
	}
	var mem, iter uint32
	var par uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &par); err != nil || mem == 0 || iter == 0 || par == 0 || mem > 256*1024 || iter > 10 || par > 8 {
		return false, false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, false
	}
	release, acquired := AcquireArgonSlot()
	if !acquired {
		return false, true
	}
	defer release()

	got := argon2.IDKey([]byte(password), salt, iter, mem, par, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, false
}

// getDummyHash initialise paresseusement un hash factice Argon2id (évite 64 Mio à chaque --healthcheck).
var (
	dummyHashOnce sync.Once
	dummyHashVal  string
)

func getDummyHash() string {
	dummyHashOnce.Do(func() {
		h, err := HashPassword("dummy-password-for-constant-time")
		if err != nil {
			panic(errors.New("impossible d'initialiser le hash factice : " + err.Error()))
		}
		dummyHashVal = h
	})
	return dummyHashVal
}
