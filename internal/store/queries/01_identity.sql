-- M1 — identity and access. Shape proved: plain SELECT by primary key.
-- This query exists to prove sqlc generation against the real schema
-- (C-002), not to serve a feature.

-- name: GetUserByID :one
SELECT id, cognito_sub, email, locale, theme, status, created_at
FROM users
WHERE id = $1;
