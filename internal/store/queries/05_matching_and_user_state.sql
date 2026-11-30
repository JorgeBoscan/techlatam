-- M5 — matching and per-user state. Shape proved: a composite-key lookup
-- (user_id, job_id). Proves generation only, not a feature (C-002).

-- name: GetUserJob :one
SELECT user_id, job_id, score, confidence, status, updated_at
FROM user_jobs
WHERE user_id = $1 AND job_id = $2;
