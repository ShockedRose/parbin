package service

import "context"

// MFAGuard gates MFA code verification. The default implementation is a no-op;
// a database-backed guard can add attempt limits or lockouts without touching
// the auth handlers.
type MFAGuard interface {
	// Allow reports whether code verification may proceed for the admin.
	Allow(ctx context.Context, adminID string) (bool, error)
	// Record persists the outcome of a verification attempt.
	Record(ctx context.Context, adminID string, success bool) error
}

type noopMFAGuard struct{}

// NewNoopMFAGuard returns an MFAGuard that never blocks and stores nothing.
func NewNoopMFAGuard() MFAGuard {
	return noopMFAGuard{}
}

func (noopMFAGuard) Allow(context.Context, string) (bool, error) {
	return true, nil
}

func (noopMFAGuard) Record(context.Context, string, bool) error {
	return nil
}
