-- Mission v0-04: personal access tokens and the one write the MCP tools make to user_jobs.

-- CreateToken stores a new token. Only the hash is ever passed in: the plaintext never reaches the database.
-- name: CreateToken :one
INSERT INTO api_tokens (id, user_id, name, hash)
VALUES ($1, $2, $3, $4)
RETURNING id, name, created_at;

-- ListTokens returns a user's live tokens, newest first. The hash column is deliberately not selected.
-- name: ListTokens :many
SELECT id, name, created_at, last_used_at
FROM api_tokens
WHERE user_id = $1
  AND revoked_at IS NULL
ORDER BY created_at DESC, id;

-- RevokeToken revokes one of the user's own live tokens. Zero rows means "not yours, unknown or already revoked".
-- name: RevokeToken :execrows
UPDATE api_tokens
SET revoked_at = now()
WHERE id = $1
  AND user_id = $2
  AND revoked_at IS NULL;

-- GetTokenByHash finds a token by the hash of what a client presented, with its owner's account status.
-- name: GetTokenByHash :one
SELECT t.id, t.user_id, t.revoked_at, t.expires_at, t.client_id, t.scope, u.status AS user_status
FROM api_tokens AS t
JOIN users AS u ON u.id = t.user_id
WHERE t.hash = $1;

-- TouchToken records a use, at most once a minute per token, and the owner's active day (UTC) once a day, on the mcp
-- channel too. The first use of any of the owner's tokens also stamps users.first_mcp_at (v1-24 funnel).
-- name: TouchToken :exec
WITH t AS (
    UPDATE api_tokens
    SET last_used_at = now()
    WHERE api_tokens.id = $1
      AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')
    RETURNING user_id
), c AS (
    INSERT INTO user_channel_days (user_id, day, channel)
    SELECT user_id, (now() AT TIME ZONE 'UTC')::date, 'mcp' FROM t
    ON CONFLICT DO NOTHING
), m AS (
    UPDATE users SET first_mcp_at = now()
    WHERE first_mcp_at IS NULL AND id IN (SELECT user_id FROM t)
)
INSERT INTO user_active_days (user_id, day)
SELECT user_id, (now() AT TIME ZONE 'UTC')::date FROM t
ON CONFLICT DO NOTHING;

-- UpsertUserJobStatus sets the user's application status for a job. It writes status, discard_reason and
-- updated_at only; a score column is never named here (spec C-003). The first time the status is saved or any later
-- step (saved, applied, interview, offer), or applied or later, the user's funnel milestone is stamped (v1-24); a later
-- discard never erases it. The row's applied_at is stamped the first time the status is applied, interview or offer
-- (insert or update) and then kept, so a later rejection never moves it (v1-60).
-- name: UpsertUserJobStatus :exec
WITH m AS (
    UPDATE users
    SET first_saved_at = COALESCE(first_saved_at, CASE WHEN $3::text IN ('saved', 'applied', 'interview', 'offer') THEN now() END),
        first_applied_at = COALESCE(first_applied_at, CASE WHEN $3::text IN ('applied', 'interview', 'offer') THEN now() END)
    WHERE id = $1
      AND (
          (first_saved_at IS NULL AND $3::text IN ('saved', 'applied', 'interview', 'offer'))
          OR (first_applied_at IS NULL AND $3::text IN ('applied', 'interview', 'offer'))
      )
)
INSERT INTO user_jobs (user_id, job_id, status, discard_reason, updated_at, applied_at)
VALUES ($1, $2, $3, $4, now(), CASE WHEN $3::text IN ('applied', 'interview', 'offer') THEN now() END)
ON CONFLICT (user_id, job_id) DO UPDATE
SET status = EXCLUDED.status,
    discard_reason = EXCLUDED.discard_reason,
    updated_at = now(),
    applied_at = COALESCE(
        user_jobs.applied_at, CASE WHEN EXCLUDED.status IN ('applied', 'interview', 'offer') THEN now() END
    );

-- DeleteUserJob clears the user own row for a job: status `new` means "no status" (v0-15). Scoped by user.
-- It deletes the whole row: safe while user_jobs holds no score (scores are computed on read); revisit if it ever does.
-- name: DeleteUserJob :exec
DELETE FROM user_jobs
WHERE user_id = $1
  AND job_id = $2;
