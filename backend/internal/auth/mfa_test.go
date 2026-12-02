package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestGenerateTOTPSecret(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret() error = %v", err)
	}

	if len(secret) < 32 {
		t.Fatalf("secret too short: %q", secret)
	}

	if strings.Contains(secret, "=") {
		t.Fatalf("secret should not be padded: %q", secret)
	}
}

func TestValidateTOTP(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret() error = %v", err)
	}

	now := time.Now()
	code, err := totp.GenerateCode(secret, now)
	if err != nil {
		t.Fatalf("GenerateCode() error = %v", err)
	}

	if !ValidateTOTP(secret, code, now) {
		t.Fatal("expected current code to be valid")
	}

	if !ValidateTOTP(secret, " "+code[:3]+" "+code[3:], now) {
		t.Fatal("expected spaced code to be valid")
	}

	if ValidateTOTP(secret, "000000", now) && code != "000000" {
		t.Fatal("expected a wrong code to be invalid")
	}

	if ValidateTOTP(secret, "", now) {
		t.Fatal("expected an empty code to be invalid")
	}

	old := now.Add(-5 * time.Minute)
	oldCode, err := totp.GenerateCode(secret, old)
	if err != nil {
		t.Fatalf("GenerateCode() error = %v", err)
	}

	if ValidateTOTP(secret, oldCode, now) {
		t.Fatal("expected an old code to be invalid")
	}
}

func TestMFATokenRoundTrip(t *testing.T) {
	token, expiresAt, err := SignMFAToken("session-secret", "admin-id", MFATokenPurposeLogin, time.Minute)
	if err != nil {
		t.Fatalf("SignMFAToken() error = %v", err)
	}

	if !expiresAt.After(time.Now()) {
		t.Fatal("expected token to expire in the future")
	}

	subject, err := ParseMFAToken("session-secret", token, MFATokenPurposeLogin)
	if err != nil {
		t.Fatalf("ParseMFAToken() error = %v", err)
	}
	if subject != "admin-id" {
		t.Fatalf("subject = %q, want admin-id", subject)
	}

	if _, err := ParseMFAToken("session-secret", token, MFATokenPurposeSetup); err == nil {
		t.Fatal("expected wrong purpose to be rejected")
	}

	if _, err := ParseMFAToken("other-secret", token, MFATokenPurposeLogin); err == nil {
		t.Fatal("expected wrong secret to be rejected")
	}

	if _, err := ParseMFAToken("session-secret", token+"x", MFATokenPurposeLogin); err == nil {
		t.Fatal("expected tampered token to be rejected")
	}

	expired, _, err := SignMFAToken("session-secret", "admin-id", MFATokenPurposeLogin, -time.Minute)
	if err != nil {
		t.Fatalf("SignMFAToken() error = %v", err)
	}

	if _, err := ParseMFAToken("session-secret", expired, MFATokenPurposeLogin); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestEncryptMFAKey(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	encrypted, err := EncryptMFAKey("session-secret", secret)
	if err != nil {
		t.Fatalf("EncryptMFAKey() error = %v", err)
	}

	if encrypted == secret {
		t.Fatal("expected ciphertext to differ from plaintext")
	}

	decrypted, err := DecryptMFAKey("session-secret", encrypted)
	if err != nil {
		t.Fatalf("DecryptMFAKey() error = %v", err)
	}
	if decrypted != secret {
		t.Fatalf("decrypted = %q, want %q", decrypted, secret)
	}

	if _, err := DecryptMFAKey("other-secret", encrypted); err == nil {
		t.Fatal("expected decryption with a different secret to fail")
	}
}

func TestTOTPURL(t *testing.T) {
	url := TOTPURL("Parbin", "admin@parbin.local", "JBSWY3DPEHPK3PXP")

	if !strings.HasPrefix(url, "otpauth://totp/") {
		t.Fatalf("unexpected url: %s", url)
	}
	if !strings.Contains(url, "secret=JBSWY3DPEHPK3PXP") {
		t.Fatalf("missing secret in url: %s", url)
	}
	if !strings.Contains(url, "issuer=Parbin") {
		t.Fatalf("missing issuer in url: %s", url)
	}
}
