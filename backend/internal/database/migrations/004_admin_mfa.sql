-- TOTP-based MFA for admin accounts.
ALTER TABLE admins ADD COLUMN IF NOT EXISTS mfa_secret TEXT;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS mfa_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS mfa_enrolled_at TIMESTAMPTZ;

-- Sessions created before MFA was enforced must not survive the rollout.
DELETE FROM sessions;
