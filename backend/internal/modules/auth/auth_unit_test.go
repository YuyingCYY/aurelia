package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
)

func TestPasswordHashAndVerify(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for password shorter than 8 chars")
	}

	h1, err := HashPassword("S3cur3P@ssw0rd!")
	if err != nil {
		t.Fatalf("HashPassword 1 failed: %v", err)
	}
	h2, err := HashPassword("S3cur3P@ssw0rd!")
	if err != nil {
		t.Fatalf("HashPassword 2 failed: %v", err)
	}
	if h1 == h2 {
		t.Fatal("expected distinct Argon2id hashes due to random salts")
	}

	ok, err := VerifyPassword("S3cur3P@ssw0rd!", h1)
	if err != nil || !ok {
		t.Fatalf("expected valid password to verify, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("WrongPassword!", h1)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail verification, ok=%v err=%v", ok, err)
	}

	if _, err := VerifyPassword("anything", "not-a-valid-hash"); err == nil {
		t.Fatal("expected error for malformed hash string")
	}
}

func TestTokenManager_AccessAndChallengeIsolation(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	tm := NewTokenManager("test-secret-at-least-32-characters-long")
	tm.now = func() time.Time { return now }

	uid := uuid.New()
	accessTok, err := tm.IssueAccessToken(uid)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}

	claims, err := tm.ParseAndValidate(accessTok, TokenTypeAccess)
	if err != nil || claims.UserID != uid {
		t.Fatalf("expected valid access token for %s, got claims=%+v err=%v", uid, claims, err)
	}

	// Edge case: 2FA challenge token MUST NOT be accepted as an access token
	challengeTok, err := tm.Issue2FAChallengeToken(uid)
	if err != nil {
		t.Fatalf("Issue2FAChallengeToken: %v", err)
	}
	if _, err := tm.ParseAndValidate(challengeTok, TokenTypeAccess); err == nil {
		t.Fatal("expected 2FA challenge token to be rejected when expecting access token")
	}

	// Edge case: expired token must be rejected
	tm.now = func() time.Time { return now.Add(AccessTokenTTL + time.Second) }
	if _, err := tm.ParseAndValidate(accessTok, TokenTypeAccess); err == nil {
		t.Fatal("expected expired access token to be rejected")
	}
}

func TestTOTPAndRecoveryCodes(t *testing.T) {
	secret, url, err := GenerateTOTP("alice@aurelia.app")
	if err != nil || secret == "" || url == "" {
		t.Fatalf("GenerateTOTP failed: secret=%q url=%q err=%v", secret, url, err)
	}

	now := time.Now()
	code, err := totp.GenerateCode(secret, now)
	if err != nil {
		t.Fatalf("totp.GenerateCode: %v", err)
	}
	if !ValidateTOTP(code, secret, now) {
		t.Fatal("expected current TOTP code to be valid")
	}
	if !ValidateTOTP(code, secret, now.Add(30*time.Second)) {
		t.Fatal("expected ±1 skew window TOTP code to be valid")
	}
	if ValidateTOTP("000000", secret, now) && code != "000000" {
		t.Fatal("expected invalid TOTP code to fail")
	}

	plain, hashes, err := GenerateRecoveryCodes()
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes: %v", err)
	}
	if len(plain) != recoveryCodeCount || len(hashes) != recoveryCodeCount {
		t.Fatalf("unexpected recovery code count: %d / %d", len(plain), len(hashes))
	}

	// First use succeeds and removes the hash
	remaining, ok := ConsumeRecoveryCode(plain[0], hashes)
	if !ok || len(remaining) != recoveryCodeCount-1 {
		t.Fatalf("expected first recovery code use to succeed, ok=%v len=%d", ok, len(remaining))
	}

	// Reusing the exact same recovery code MUST fail
	if _, ok := ConsumeRecoveryCode(plain[0], remaining); ok {
		t.Fatal("expected reused recovery code to be rejected")
	}
}
