package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"parbin/backend/internal/auth"
	"parbin/backend/internal/store"
)

type fakeMFAGuard struct {
	allow        bool
	allowErr     error
	recordErr    error
	allowedIDs   []string
	recordedIDs  []string
	recordedPass []bool
}

func (f *fakeMFAGuard) Allow(_ context.Context, adminID string) (bool, error) {
	f.allowedIDs = append(f.allowedIDs, adminID)
	return f.allow, f.allowErr
}

func (f *fakeMFAGuard) Record(_ context.Context, adminID string, success bool) error {
	f.recordedIDs = append(f.recordedIDs, adminID)
	f.recordedPass = append(f.recordedPass, success)
	return f.recordErr
}

func newTestAuthService(t *testing.T, guard MFAGuard) (*AuthService, store.Admin) {
	t.Helper()

	const sessionSecret = "test-session-secret"
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret() error = %v", err)
	}

	encrypted, err := auth.EncryptMFAKey(sessionSecret, secret)
	if err != nil {
		t.Fatalf("EncryptMFAKey() error = %v", err)
	}

	admin := store.Admin{
		ID:         "admin-id",
		Email:      "admin@parbin.local",
		MFAEnabled: true,
		MFASecret:  &encrypted,
	}

	service := &AuthService{
		sessionSecret: sessionSecret,
		mfaGuard:      guard,
	}

	return service, admin
}

func currentTOTP(t *testing.T, admin store.Admin, sessionSecret string) string {
	t.Helper()

	secret, err := auth.DecryptMFAKey(sessionSecret, *admin.MFASecret)
	if err != nil {
		t.Fatalf("DecryptMFAKey() error = %v", err)
	}

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("GenerateCode() error = %v", err)
	}

	return code
}

func TestCheckMFACodeSuccess(t *testing.T) {
	guard := &fakeMFAGuard{allow: true}
	service, admin := newTestAuthService(t, guard)
	code := currentTOTP(t, admin, service.sessionSecret)

	if err := service.checkMFACode(context.Background(), admin, code); err != nil {
		t.Fatalf("checkMFACode() error = %v", err)
	}

	if len(guard.allowedIDs) != 1 || guard.allowedIDs[0] != admin.ID {
		t.Fatalf("Allow calls = %v, want [%s]", guard.allowedIDs, admin.ID)
	}
	if len(guard.recordedPass) != 1 || !guard.recordedPass[0] {
		t.Fatalf("Record calls = %v, want [true]", guard.recordedPass)
	}
}

func TestCheckMFACodeWrongCode(t *testing.T) {
	guard := &fakeMFAGuard{allow: true}
	service, admin := newTestAuthService(t, guard)

	err := service.checkMFACode(context.Background(), admin, "000000")
	if !errors.Is(err, ErrInvalidMFACode) {
		t.Fatalf("checkMFACode() error = %v, want ErrInvalidMFACode", err)
	}

	if len(guard.recordedPass) != 1 || guard.recordedPass[0] {
		t.Fatalf("Record calls = %v, want [false]", guard.recordedPass)
	}
}

func TestCheckMFACodeLockedOut(t *testing.T) {
	guard := &fakeMFAGuard{allow: false}
	service, admin := newTestAuthService(t, guard)

	err := service.checkMFACode(context.Background(), admin, "123456")
	if !errors.Is(err, ErrMFALockedOut) {
		t.Fatalf("checkMFACode() error = %v, want ErrMFALockedOut", err)
	}

	if len(guard.recordedPass) != 0 {
		t.Fatalf("expected no Record calls when locked out, got %v", guard.recordedPass)
	}
}

func TestCheckMFACodeRecordError(t *testing.T) {
	recordErr := errors.New("store unavailable")
	guard := &fakeMFAGuard{allow: true, recordErr: recordErr}
	service, admin := newTestAuthService(t, guard)
	code := currentTOTP(t, admin, service.sessionSecret)

	err := service.checkMFACode(context.Background(), admin, code)
	if !errors.Is(err, recordErr) {
		t.Fatalf("checkMFACode() error = %v, want %v", err, recordErr)
	}
}
