package auth

import (
	"strings"
	"testing"
)

func TestAppPasswordGenerateAndVerify(t *testing.T) {
	plain, prefix, hash, err := GenerateAppPassword()
	if err != nil {
		t.Fatalf("GenerateAppPassword: %v", err)
	}
	if !strings.HasPrefix(plain, "cld_") || len(plain) < 32 {
		t.Fatalf("format inattendu: %q", plain)
	}
	if !strings.HasPrefix(plain, prefix) || len(prefix) != 12 {
		t.Fatalf("préfixe inattendu: %q vs %q", prefix, plain)
	}
	if !VerifyAppPassword(plain, hash) {
		t.Fatalf("vérification devrait réussir")
	}
	if VerifyAppPassword(plain+"x", hash) {
		t.Fatalf("vérification devrait échouer sur secret altéré")
	}
	if VerifyAppPassword("", hash) || VerifyAppPassword(plain, "invalide") {
		t.Fatalf("vérification devrait échouer sur entrées vides ou invalides")
	}
}

func TestArgon2idRejectsExcessiveMemoryParams(t *testing.T) {
	malicious := "$argon2id$v=19$m=999999,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if VerifyPassword("anything", malicious) {
		t.Fatalf("un hash avec m > 256 MiB doit être refusé")
	}
}
