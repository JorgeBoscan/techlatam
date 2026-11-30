-- M7 — AI, CV content and reviews. Shape proved: a jsonb column
-- (content_json) on a second cluster. Proves generation only, not a
-- feature (C-002).

-- name: GetCVContent :one
SELECT user_id, content_json, schema_version, created_at
FROM cv_contents
WHERE user_id = $1;
