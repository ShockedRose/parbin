package service

import "errors"

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrValidation         = errors.New("validation failed")
	ErrInvalidMFACode     = errors.New("invalid authentication code")
	ErrMFATokenInvalid    = errors.New("mfa challenge expired or invalid")
	ErrMFALockedOut       = errors.New("too many authentication attempts")
)
