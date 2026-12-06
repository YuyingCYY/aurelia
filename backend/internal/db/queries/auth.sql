-- name: CreateUser :one
INSERT INTO users (id, email, password_hash, display_name, base_currency, timezone)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, email, password_hash, display_name, base_currency, timezone,
          totp_secret_enc, totp_secret_nonce, totp_enabled, recovery_codes_hash,
          created_at, updated_at;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, display_name, base_currency, timezone,
       totp_secret_enc, totp_secret_nonce, totp_enabled, recovery_codes_hash,
       created_at, updated_at
FROM users
WHERE lower(email) = lower($1);

-- name: GetUserByID :one
SELECT id, email, password_hash, display_name, base_currency, timezone,
       totp_secret_enc, totp_secret_nonce, totp_enabled, recovery_codes_hash,
       created_at, updated_at
FROM users
WHERE id = $1;

-- name: SetUserPendingTOTP :exec
UPDATE users
SET totp_secret_enc = $2,
    totp_secret_nonce = $3,
    updated_at = NOW()
WHERE id = $1;

-- name: EnableUserTOTP :exec
UPDATE users
SET totp_enabled = TRUE,
    recovery_codes_hash = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: UpdateUserRecoveryCodes :exec
UPDATE users
SET recovery_codes_hash = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: DisableUserTOTP :exec
UPDATE users
SET totp_enabled = FALSE,
    totp_secret_enc = NULL,
    totp_secret_nonce = NULL,
    recovery_codes_hash = '{}',
    updated_at = NOW()
WHERE id = $1;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, device_info, ip_address, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, user_id, family_id, token_hash, device_info, ip_address, expires_at, revoked_at, created_at;

-- name: GetRefreshTokenByHash :one
SELECT id, user_id, family_id, token_hash, device_info, ip_address, expires_at, revoked_at, created_at
FROM refresh_tokens
WHERE token_hash = $1;

-- name: RevokeRefreshTokenByID :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE family_id = $1 AND revoked_at IS NULL;

-- name: ListActiveSessionsByUser :many
SELECT id, device_info, ip_address, expires_at, created_at
FROM refresh_tokens
WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW()
ORDER BY created_at DESC;

-- name: RevokeSessionByUserAndID :execrows
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: CreateAuditLog :exec
INSERT INTO audit_logs (id, user_id, action, ip_address, user_agent, metadata)
VALUES ($1, $2, $3, $4, $5, $6);
