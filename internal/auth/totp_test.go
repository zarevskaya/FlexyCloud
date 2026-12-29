package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPAndReplayGuard(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	if len(secret) != 32 {
		t.Fatalf("secret len = %d, want 32", len(secret))
	}

	uri := BuildOTPAuthURL("Cloud", "alice", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected otpauth url: %s", uri)
	}

	now := time.Unix(1_700_000_000, 0)
	step := now.Unix() / totpPeriod
	code, err := ComputeTOTPCode(secret, step)
	if err != nil || len(code) != 6 {
		t.Fatalf("ComputeTOTPCode: %q %v", code, err)
	}

	gotStep, ok := ValidateTOTP(secret, code, now)
	if !ok || gotStep != step {
		t.Fatalf("ValidateTOTP failed: step=%d ok=%v", gotStep, ok)
	}

	// Tolérance de ±1 fenêtre (30s)
	if _, ok := ValidateTOTP(secret, code, now.Add(30*time.Second)); !ok {
		t.Fatalf("expected +1 step tolerance")
	}
	if _, ok := ValidateTOTP(secret, code, now.Add(90*time.Second)); ok {
		t.Fatalf("expected expired code to fail")
	}

	// Protection anti-rejeu
	guard := NewTOTPReplayGuard()
	if !guard.Accept("u1", step) {
		t.Fatalf("first accept should succeed")
	}
	if guard.Accept("u1", step) {
		t.Fatalf("replay in same step must fail")
	}
	if !guard.Accept("u1", step+1) {
		t.Fatalf("next step should succeed")
	}
}

func TestRecoveryCodesSaltedAndSingleUse(t *testing.T) {
	plain, hashes, err := GenerateRecoveryCodes(8)
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes: %v", err)
	}
	if len(plain) != 8 || len(hashes) != 8 {
		t.Fatalf("unexpected counts: %d / %d", len(plain), len(hashes))
	}

	// Utilisation valide (insensible aux tirets/casse)
	rem, ok := ConsumeRecoveryCode(strings.ToLower(strings.ReplaceAll(plain[0], "-", " ")), hashes)
	if !ok || len(rem) != 7 {
		t.Fatalf("ConsumeRecoveryCode first use failed: ok=%v len=%d", ok, len(rem))
	}

	// Réutilisation refusée
	if _, ok := ConsumeRecoveryCode(plain[0], rem); ok {
		t.Fatalf("reused recovery code must fail")
	}

	// Code invalide refusé
	if _, ok := ConsumeRecoveryCode("AAAA-BBBB-CCCC-DDDD", rem); ok {
		t.Fatalf("invalid recovery code must fail")
	}
}
