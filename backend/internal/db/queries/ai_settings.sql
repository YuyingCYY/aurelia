-- ============================================================================
-- Gemini BYOK AI Settings (AES-256-GCM encrypted at rest)
-- ============================================================================

-- name: GetUserAISettings :one
SELECT id, gemini_api_key_enc, gemini_api_key_nonce, gemini_api_key_version, gemini_preferred_model
FROM users
WHERE id = $1;

-- name: UpdateUserAIKeyAndModel :one
UPDATE users
SET gemini_api_key_enc     = $2,
    gemini_api_key_nonce   = $3,
    gemini_api_key_version = $4,
    gemini_preferred_model = $5,
    updated_at             = NOW()
WHERE id = $1
RETURNING id, gemini_api_key_enc, gemini_api_key_nonce, gemini_api_key_version, gemini_preferred_model;

-- name: UpdateUserAIModelOnly :one
UPDATE users
SET gemini_preferred_model = $2,
    updated_at             = NOW()
WHERE id = $1
RETURNING id, gemini_api_key_enc, gemini_api_key_nonce, gemini_api_key_version, gemini_preferred_model;

-- name: ClearUserAIKey :exec
UPDATE users
SET gemini_api_key_enc   = NULL,
    gemini_api_key_nonce = NULL,
    updated_at           = NOW()
WHERE id = $1;
