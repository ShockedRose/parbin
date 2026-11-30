package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"parbin/backend/internal/auth"
	"parbin/backend/internal/store"
)

// LoginResult describes the state after a password check. A session token is
// only present once MFA has been completed; otherwise MFAToken must be used to
// either verify the second factor or enroll an authenticator app.
type LoginResult struct {
	Admin             store.Admin
	Token             string
	ExpiresAt         time.Time
	MFARequired       bool
	MFASetupRequired  bool
	MFAToken          string
	MFATokenExpiresAt time.Time
}

type AuthService struct {
	admins          *store.AdminStore
	sessions        *store.SessionStore
	sessionSecret   string
	sessionTTL      time.Duration
	mfaIssuer       string
	mfaChallengeTTL time.Duration
	mfaGuard        MFAGuard
}

func NewAuthService(
	admins *store.AdminStore,
	sessions *store.SessionStore,
	sessionSecret string,
	sessionTTL time.Duration,
	mfaIssuer string,
	mfaChallengeTTL time.Duration,
	mfaGuard MFAGuard,
) *AuthService {
	if mfaGuard == nil {
		mfaGuard = NewNoopMFAGuard()
	}

	return &AuthService{
		admins:          admins,
		sessions:        sessions,
		sessionSecret:   sessionSecret,
		sessionTTL:      sessionTTL,
		mfaIssuer:       mfaIssuer,
		mfaChallengeTTL: mfaChallengeTTL,
		mfaGuard:        mfaGuard,
	}
}

func (s *AuthService) EnsureSeedAdmin(ctx context.Context, email, password string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	password = strings.TrimSpace(password)
	if email == "" || password == "" {
		return fmt.Errorf("%w: seed admin email and password are required", ErrValidation)
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash seed admin password: %w", err)
	}

	return s.admins.EnsureSeedAdmin(ctx, email, hash)
}

func (s *AuthService) Login(ctx context.Context, email, password string) (LoginResult, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	password = strings.TrimSpace(password)
	if email == "" || password == "" {
		return LoginResult{}, fmt.Errorf("%w: email and password are required", ErrValidation)
	}

	admin, err := s.admins.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return LoginResult{}, ErrInvalidCredentials
		}
		return LoginResult{}, err
	}

	if err := auth.CheckPassword(admin.PasswordHash, password); err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}

	setupRequired := !admin.MFAEnabled || admin.MFASecret == nil
	purpose := auth.MFATokenPurposeLogin
	if setupRequired {
		purpose = auth.MFATokenPurposeSetup
	}

	mfaToken, expiresAt, err := auth.SignMFAToken(s.sessionSecret, admin.ID, purpose, s.mfaChallengeTTL)
	if err != nil {
		return LoginResult{}, fmt.Errorf("create mfa challenge: %w", err)
	}

	return LoginResult{
		Admin:             admin,
		MFARequired:       true,
		MFASetupRequired:  setupRequired,
		MFAToken:          mfaToken,
		MFATokenExpiresAt: expiresAt,
	}, nil
}

func (s *AuthService) BeginMFASetup(ctx context.Context, mfaToken string) (string, string, error) {
	admin, err := s.adminFromMFAToken(ctx, mfaToken, auth.MFATokenPurposeSetup)
	if err != nil {
		return "", "", err
	}

	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return "", "", err
	}

	encrypted, err := auth.EncryptMFAKey(s.sessionSecret, secret)
	if err != nil {
		return "", "", err
	}

	if err := s.admins.SetMFASecret(ctx, admin.ID, encrypted); err != nil {
		return "", "", err
	}

	return secret, auth.TOTPURL(s.mfaIssuer, admin.Email, secret), nil
}

func (s *AuthService) ConfirmMFASetup(ctx context.Context, mfaToken, code string) (store.Admin, string, time.Time, error) {
	admin, err := s.adminFromMFAToken(ctx, mfaToken, auth.MFATokenPurposeSetup)
	if err != nil {
		return store.Admin{}, "", time.Time{}, err
	}

	if err := s.checkMFACode(ctx, admin, code); err != nil {
		return store.Admin{}, "", time.Time{}, err
	}

	if err := s.admins.EnableMFA(ctx, admin.ID); err != nil {
		return store.Admin{}, "", time.Time{}, err
	}
	admin.MFAEnabled = true

	token, expiresAt, err := s.createSession(ctx, admin)
	if err != nil {
		return store.Admin{}, "", time.Time{}, err
	}

	return admin, token, expiresAt, nil
}

func (s *AuthService) VerifyMFA(ctx context.Context, mfaToken, code string) (store.Admin, string, time.Time, error) {
	admin, err := s.adminFromMFAToken(ctx, mfaToken, auth.MFATokenPurposeLogin)
	if err != nil {
		return store.Admin{}, "", time.Time{}, err
	}

	if !admin.MFAEnabled || admin.MFASecret == nil {
		return store.Admin{}, "", time.Time{}, ErrMFATokenInvalid
	}

	if err := s.checkMFACode(ctx, admin, code); err != nil {
		return store.Admin{}, "", time.Time{}, err
	}

	token, expiresAt, err := s.createSession(ctx, admin)
	if err != nil {
		return store.Admin{}, "", time.Time{}, err
	}

	return admin, token, expiresAt, nil
}

func (s *AuthService) DisableMFA(ctx context.Context, adminID, code string) error {
	admin, err := s.admins.GetByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrUnauthorized
		}
		return err
	}

	if !admin.MFAEnabled || admin.MFASecret == nil {
		return fmt.Errorf("%w: multi-factor authentication is not enabled", ErrValidation)
	}

	if err := s.checkMFACode(ctx, admin, code); err != nil {
		return err
	}

	if err := s.admins.ClearMFA(ctx, admin.ID); err != nil {
		return err
	}

	return s.sessions.DeleteByAdminID(ctx, admin.ID)
}

func (s *AuthService) ResetMFA(ctx context.Context, adminID, code string) (LoginResult, error) {
	admin, err := s.admins.GetByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return LoginResult{}, ErrUnauthorized
		}
		return LoginResult{}, err
	}

	if !admin.MFAEnabled || admin.MFASecret == nil {
		return LoginResult{}, fmt.Errorf("%w: multi-factor authentication is not enabled", ErrValidation)
	}

	if err := s.checkMFACode(ctx, admin, code); err != nil {
		return LoginResult{}, err
	}

	if err := s.admins.ClearMFA(ctx, admin.ID); err != nil {
		return LoginResult{}, err
	}

	if err := s.sessions.DeleteByAdminID(ctx, admin.ID); err != nil {
		return LoginResult{}, err
	}

	mfaToken, expiresAt, err := auth.SignMFAToken(
		s.sessionSecret,
		admin.ID,
		auth.MFATokenPurposeSetup,
		s.mfaChallengeTTL,
	)
	if err != nil {
		return LoginResult{}, fmt.Errorf("create mfa challenge: %w", err)
	}

	return LoginResult{
		Admin:             admin,
		MFARequired:       true,
		MFASetupRequired:  true,
		MFAToken:          mfaToken,
		MFATokenExpiresAt: expiresAt,
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}

	tokenHash := auth.HashSessionToken(s.sessionSecret, token)
	return s.sessions.DeleteByHash(ctx, tokenHash)
}

func (s *AuthService) GetAdminFromToken(ctx context.Context, token string) (store.Admin, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return store.Admin{}, ErrUnauthorized
	}

	tokenHash := auth.HashSessionToken(s.sessionSecret, token)
	admin, err := s.sessions.GetAdminByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.Admin{}, ErrUnauthorized
		}
		return store.Admin{}, err
	}

	return admin, nil
}

func (s *AuthService) CleanupExpiredSessions(ctx context.Context) error {
	return s.sessions.DeleteExpired(ctx)
}

// checkMFACode is the single entry point for TOTP verification. Attempt limits
// or lockouts belong in MFAGuard so this flow does not need to change.
func (s *AuthService) checkMFACode(ctx context.Context, admin store.Admin, code string) error {
	allowed, err := s.mfaGuard.Allow(ctx, admin.ID)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrMFALockedOut
	}

	if admin.MFASecret == nil {
		return ErrInvalidMFACode
	}

	secret, err := auth.DecryptMFAKey(s.sessionSecret, *admin.MFASecret)
	if err != nil {
		return err
	}

	ok := auth.ValidateTOTP(secret, code, time.Now())
	if err := s.mfaGuard.Record(ctx, admin.ID, ok); err != nil {
		return err
	}
	if !ok {
		return ErrInvalidMFACode
	}

	return nil
}

func (s *AuthService) adminFromMFAToken(ctx context.Context, mfaToken, purpose string) (store.Admin, error) {
	mfaToken = strings.TrimSpace(mfaToken)
	if mfaToken == "" {
		return store.Admin{}, ErrMFATokenInvalid
	}

	adminID, err := auth.ParseMFAToken(s.sessionSecret, mfaToken, purpose)
	if err != nil {
		return store.Admin{}, ErrMFATokenInvalid
	}

	admin, err := s.admins.GetByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.Admin{}, ErrMFATokenInvalid
		}
		return store.Admin{}, err
	}

	return admin, nil
}

func (s *AuthService) createSession(ctx context.Context, admin store.Admin) (string, time.Time, error) {
	token, err := auth.NewSessionToken()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create session token: %w", err)
	}

	expiresAt := time.Now().Add(s.sessionTTL)
	tokenHash := auth.HashSessionToken(s.sessionSecret, token)
	if _, err := s.sessions.Create(ctx, admin.ID, tokenHash, expiresAt); err != nil {
		return "", time.Time{}, err
	}

	return token, expiresAt, nil
}
