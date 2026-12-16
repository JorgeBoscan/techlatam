-- M1 — identity and access. Shape proved: plain SELECT by primary key.
-- This query exists to prove sqlc generation against the real schema
-- (C-002), not to serve a feature.

-- name: GetUserByID :one
SELECT id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
       status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at
FROM users
WHERE id = $1;

-- name: GetUserByCognitoSub :one
SELECT id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
       status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at FROM users WHERE cognito_sub = $1;

-- name: CreateUser :one
-- ON CONFLICT DO NOTHING has no target on purpose: it covers both the
-- cognito_sub and the lower(email) unique indexes. A hit returns no row.
INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, $2, $3, $4)
ON CONFLICT DO NOTHING
RETURNING id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
       status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at;

-- name: CountActiveUsers :one
SELECT count(*) FROM users WHERE status = 'active';
