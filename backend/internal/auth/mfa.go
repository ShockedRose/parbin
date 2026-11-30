package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	MFATokenPurposeLogin = "login"
	MFATokenPurposeSetup = "setup"
)

var ErrMFATokenInvalid = errors.New("invalid or expired mfa token")

type mfaTokenPayload struct {
	Subject   string `json:"sub"`
	Purpose   string `json:"purpose"`
	ExpiresAt int64  `json:"exp"`
}

// GenerateTOTPSecret returns a base32 secret suitable for authenticator apps.
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate totp secret: %w", err)
	}

	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

// TOTPURL builds the otpauth:// URI encoded in authenticator QR codes.
func TOTPURL(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	values := url.Values{}
	values.Set("secret", secret)
	values.Set("issuer", issuer)
	values.Set("algorithm", "SHA1")
	values.Set("digits", "6")
	values.Set("period", "30")

	return "otpauth://totp/" + label + "?" + values.Encode()
}

// ValidateTOTP checks a 6-digit code against the secret, tolerating one step
// of clock drift in either direction.
func ValidateTOTP(secret, code string, now time.Time) bool {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if code == "" {
		return false
	}

	valid, err := totp.ValidateCustom(code, secret, now.UTC(), totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		return false
	}

	return valid
}

// SignMFAToken issues a short-lived, purpose-scoped token used between the
// password step and the second factor step.
func SignMFAToken(sessionSecret, adminID, purpose string, ttl time.Duration) (string, time.Time, error) {
	expiresAt := time.Now().Add(ttl)
	payload, err := json.Marshal(mfaTokenPayload{
		Subject:   adminID,
		Purpose:   purpose,
		ExpiresAt: expiresAt.Unix(),
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("encode mfa token: %w", err)
	}

	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signature := signMFAToken(sessionSecret, encodedPayload)

	return encodedPayload + "." + signature, expiresAt, nil
}

// ParseMFAToken validates the signature, expiry and purpose of a token and
// returns the admin id it was issued for.
func ParseMFAToken(sessionSecret, token, purpose string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", ErrMFATokenInvalid
	}

	expected := signMFAToken(sessionSecret, parts[0])
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return "", ErrMFATokenInvalid
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", ErrMFATokenInvalid
	}

	var payload mfaTokenPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return "", ErrMFATokenInvalid
	}

	if payload.Purpose != purpose || payload.Subject == "" {
		return "", ErrMFATokenInvalid
	}

	if time.Now().After(time.Unix(payload.ExpiresAt, 0)) {
		return "", ErrMFATokenInvalid
	}

	return payload.Subject, nil
}

// EncryptMFAKey encrypts the TOTP secret at rest with a key derived from the
// session secret, using AES-256-GCM.
func EncryptMFAKey(sessionSecret, plaintext string) (string, error) {
	gcm, err := newMFACipher(sessionSecret)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate mfa nonce: %w", err)
	}

	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// DecryptMFAKey reverses EncryptMFAKey.
func DecryptMFAKey(sessionSecret, encoded string) (string, error) {
	gcm, err := newMFACipher(sessionSecret)
	if err != nil {
		return "", err
	}

	sealed, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode mfa secret: %w", err)
	}

	if len(sealed) < gcm.NonceSize() {
		return "", fmt.Errorf("decode mfa secret: ciphertext too short")
	}

	nonce, ciphertext := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt mfa secret: %w", err)
	}

	return string(plaintext), nil
}

func signMFAToken(sessionSecret, payload string) string {
	mac := hmac.New(sha256.New, []byte(sessionSecret))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func newMFACipher(sessionSecret string) (cipher.AEAD, error) {
	key := sha256.Sum256([]byte("parbin:mfa-secret:" + sessionSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("create mfa cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create mfa gcm: %w", err)
	}

	return gcm, nil
}
