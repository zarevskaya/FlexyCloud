package auth

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"cloud/internal/db"
)

func TestArgon2idPassword(t *testing.T) {
	h, err := HashPassword("MonSuperMotDePasse123!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword("MonSuperMotDePasse123!", h) {
		t.Fatal("expected valid password to verify")
	}
	if VerifyPassword("mauvais-mot-de-passe", h) {
		t.Fatal("expected wrong password to fail")
	}
	if VerifyPassword("x", "$argon2id$corrompu") {
		t.Fatal("expected malformed hash to fail")
	}
}

func TestManagerSetupAndSession(t *testing.T) {
	ctx := context.Background()
	repo, err := db.Open(ctx, filepath.Join(t.TempDir(), "cloud.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer repo.Close()

	mgr, err := NewManager(ctx, repo, NewLocalProvider(repo), 24, 60, false)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if !mgr.SetupPending() {
		t.Fatal("expected setup pending on empty DB")
	}
	code := mgr.SetupCode()
	if !mgr.VerifySetupCode(code) || mgr.VerifySetupCode("AAAA-BBBB-CCCC") {
		t.Fatal("setup code verification mismatch")
	}

	hash, err := HashPassword("unmotdepasselong12")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if err := repo.CreateUser(ctx, db.User{ID: "u1", Username: "admin", PasswordHash: hash, Role: "admin"}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	mgr.CompleteSetup()

	u, err := mgr.Authenticate(ctx, "ADMIN", "unmotdepasselong12")
	if err != nil || u.ID != "u1" {
		t.Fatalf("Authenticate failed: %v", err)
	}
	if _, err := mgr.Authenticate(ctx, "admin", "wrong"); err == nil {
		t.Fatal("expected wrong password to fail")
	}

	tok, err := mgr.StartSession(ctx, u.ID, "127.0.0.1", "test-agent")
	if err != nil || len(tok) != 64 {
		t.Fatalf("StartSession: %v", err)
	}
	got, _, err := mgr.ValidateSession(ctx, tok, true)
	if err != nil || got.ID != "u1" {
		t.Fatalf("ValidateSession: %v", err)
	}
	if err := mgr.EndSession(ctx, tok); err != nil {
		t.Fatalf("EndSession: %v", err)
	}
	if _, _, err := mgr.ValidateSession(ctx, tok, false); err == nil {
		t.Fatal("expected session invalid after EndSession")
	}
}

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter()
	now := time.Now()
	rl.now = func() time.Time { return now }

	for i := 0; i < 5; i++ {
		if !rl.Reserve("10.0.0.1") {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}
	if rl.Reserve("10.0.0.1") {
		t.Fatal("6th attempt should be blocked")
	}
	now = now.Add(16 * time.Minute)
	if !rl.Reserve("10.0.0.1") {
		t.Fatal("attempt after block window should succeed")
	}
	rl.Release("10.0.0.1")
}
