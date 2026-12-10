-- M2 — profile and consent. Shape proved: a jsonb column (cv_json,
-- prefs_json). Proves generation only, not a feature (C-002).

-- name: GetProfile :one
SELECT user_id, cv_json, prefs_json, schema_version, updated_at, source
FROM profiles
WHERE user_id = $1;
