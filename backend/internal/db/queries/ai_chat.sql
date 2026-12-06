-- ============================================================================
-- AI Conversations & Messages (Copilot Chat History + Token Usage)
-- ============================================================================

-- name: CreateAIConversation :one
INSERT INTO ai_conversations (id, user_id, title)
VALUES ($1, $2, $3)
RETURNING id, user_id, title, created_at, updated_at;

-- name: ListAIConversationsByUser :many
SELECT id, user_id, title, created_at, updated_at
FROM ai_conversations
WHERE user_id = $1
ORDER BY updated_at DESC
LIMIT $2;

-- name: GetAIConversationByUserAndID :one
SELECT id, user_id, title, created_at, updated_at
FROM ai_conversations
WHERE id = $1 AND user_id = $2;

-- name: TouchAIConversation :exec
UPDATE ai_conversations
SET title      = COALESCE(NULLIF($3, ''), title),
    updated_at = NOW()
WHERE id = $1 AND user_id = $2;

-- name: DeleteAIConversationByUserAndID :execrows
DELETE FROM ai_conversations
WHERE id = $1 AND user_id = $2;

-- name: CreateAIMessage :one
INSERT INTO ai_messages (id, conversation_id, role, content, tool_calls, token_usage)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, conversation_id, role, content, tool_calls, token_usage, created_at;

-- name: ListAIMessagesByConversation :many
SELECT id, conversation_id, role, content, tool_calls, token_usage, created_at
FROM ai_messages
WHERE conversation_id = $1
ORDER BY created_at ASC;
