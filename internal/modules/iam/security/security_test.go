package security_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
)

func fastArgon2() security.Argon2Params {
	return security.Argon2Params{
		Memory:      8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
}

func TestArgon2idHashAndVerify(t *testing.T) {
	hash, err := security.HashPassword("S3cur3P@ssword!", fastArgon2())
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected PHC prefix: %s", hash)
	}

	ok, err := security.VerifyPassword("S3cur3P@ssword!", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password to verify, ok=%v err=%v", ok, err)
	}

	ok, err = security.VerifyPassword("wrong-password", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail verification, ok=%v err=%v", ok, err)
	}
}

func TestJWTAccessTokenLifecycle(t *testing.T) {
	tm, err := security.NewTokenManager("super-secret-signing-key-at-least-32-bytes!", "rukuno-api", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenManager failed: %v", err)
	}

	uid := uuid.New()
	tid := uuid.New()
	sid := uuid.New()
	signed, exp, err := tm.IssueAccessToken(security.AccessClaims{
		UserID:    uid,
		TenantID:  tid,
		SessionID: sid,
		Email:     "alice@rukuno.io",
		Roles:     []string{"hr_admin"},
	})
	if err != nil || signed == "" || exp.Before(time.Now()) {
		t.Fatalf("IssueAccessToken failed: err=%v exp=%v", err, exp)
	}

	claims, err := tm.VerifyAccessToken(signed)
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.UserID != uid || claims.TenantID != tid || claims.SessionID != sid {
		t.Fatalf("claims mismatch: %+v", claims)
	}

	// Tampered token must fail
	if _, err := tm.VerifyAccessToken(signed + "tamper"); err == nil {
		t.Fatal("expected tampered token to be rejected")
	}

	// Wrong secret must fail
	otherTM, _ := security.NewTokenManager("different-secret-signing-key-at-least-32-bytes!", "rukuno-api", 15*time.Minute)
	if _, err := otherTM.VerifyAccessToken(signed); err == nil {
		t.Fatal("expected token signed with different secret to be rejected")
	}
}

func TestLoginGuardRateLimitAndLockout(t *testing.T) {
	ctx := context.Background()
	guard := security.NewLoginGuard(nil, 3, time.Minute, time.Minute, 2, time.Minute)

	// Per-IP rate limit (max 2)
	if !guard.CheckLoginRateLimit(ctx, "10.0.0.1") || !guard.CheckLoginRateLimit(ctx, "10.0.0.1") {
		t.Fatal("first two attempts should be allowed")
	}
	if guard.CheckLoginRateLimit(ctx, "10.0.0.1") {
		t.Fatal("third attempt from same IP should be rate limited")
	}

	// Per-account lockout (max 3 failures)
	key := security.AccountKey("acme", "bob@acme.io")
	if guard.RecordLoginFailure(ctx, key) {
		t.Fatal("should not lock on attempt 1")
	}
	if guard.RecordLoginFailure(ctx, key) {
		t.Fatal("should not lock on attempt 2")
	}
	if !guard.RecordLoginFailure(ctx, key) {
		t.Fatal("should lock on attempt 3")
	}
	if locked, rem := guard.IsAccountLocked(ctx, key); !locked || rem <= 0 {
		t.Fatalf("expected account to be locked, locked=%v rem=%v", locked, rem)
	}

	guard.ClearLoginFailures(ctx, key)
	if locked, _ := guard.IsAccountLocked(ctx, key); locked {
		t.Fatal("expected lockout cleared")
	}
}

func TestAuditRedactFields(t *testing.T) {
	redacted := security.RedactFields(map[string]any{
		"email":         "alice@rukuno.io",
		"password":      "plaintext123",
		"refresh_token": "tok_abc",
		"reset_token":   "rst_xyz",
	})
	if redacted["email"] != "alice@rukuno.io" {
		t.Errorf("non-sensitive field altered: %v", redacted["email"])
	}
	for _, k := range []string{"password", "refresh_token", "reset_token"} {
		if redacted[k] != "[REDACTED]" {
			t.Errorf("expected %s to be redacted, got %v", k, redacted[k])
		}
	}
}
