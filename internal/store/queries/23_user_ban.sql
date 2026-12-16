-- v0-25 ban a user. The admin list and the suggestions return an email, a status, dates and counts: never a profile.

-- name: GetUserForUpdate :one
SELECT id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
       status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at
FROM users
WHERE id = $1
FOR UPDATE;

-- name: BanUser :one
-- A banned or deleted account is not a target: no row comes back and the caller answers 409.
UPDATE users
SET status_before_ban = status, status = 'banned', banned_at = now()
WHERE id = $1 AND status NOT IN ('banned', 'deleted')
RETURNING id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
          status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at;

-- name: UnbanUser :one
-- Only a banned account, back to the status it had before.
UPDATE users
SET status = status_before_ban, status_before_ban = NULL, banned_at = NULL
WHERE id = $1 AND status = 'banned' AND status_before_ban IS NOT NULL
RETURNING id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
          status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at;

-- name: LetInUser :one
-- Only a waitlisted account, to active. It reads no user cap: the cap only places new sign-ups.
UPDATE users
SET status = 'active'
WHERE id = $1 AND status = 'waitlist'
RETURNING id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
          status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at;

-- name: RevokeAllTokensForUser :execrows
UPDATE api_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: SetCognitoUsername :exec
-- One write, and only when the stored name differs.
UPDATE users SET cognito_username = $2 WHERE id = $1 AND cognito_username IS DISTINCT FROM $2;

-- name: GetUserStatusByEmail :one
SELECT status FROM users WHERE lower(email) = lower($1);

-- name: AdminGetUser :one
SELECT u.id, u.email, u.status, u.created_at, u.last_web_active_at,
       (SELECT count(*) FROM user_jobs j WHERE j.user_id = u.id AND j.status = 'saved') AS saved_count,
       (SELECT count(*) FROM user_jobs j WHERE j.user_id = u.id AND j.status = 'applied') AS applied_count,
       EXISTS (SELECT 1 FROM ai_grants g WHERE g.user_id = u.id) AS ai_grant
FROM users u
WHERE u.id = $1;

-- name: AdminListUsers :many
-- status 'all' means every account that exists. prefix is an already escaped, lowercased LIKE pattern, or ''.
-- Keyset on (created_at, id) newest first: has_cursor false ignores the cursor pair.
SELECT u.id, u.email, u.status, u.created_at, u.last_web_active_at,
       (SELECT count(*) FROM user_jobs j WHERE j.user_id = u.id AND j.status = 'saved') AS saved_count,
       (SELECT count(*) FROM user_jobs j WHERE j.user_id = u.id AND j.status = 'applied') AS applied_count,
       EXISTS (SELECT 1 FROM ai_grants g WHERE g.user_id = u.id) AS ai_grant
FROM users u
WHERE u.status <> 'deleted'
  AND (NOT sqlc.arg(created_today)::bool
       OR u.created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')
  AND (sqlc.arg(status)::text = 'all' OR u.status = sqlc.arg(status)::text)
  AND (sqlc.arg(prefix)::text = '' OR lower(u.email) LIKE sqlc.arg(prefix)::text ESCAPE '\')
  AND (NOT sqlc.arg(has_cursor)::bool
       OR (u.created_at, u.id) < (sqlc.arg(cursor_created_at)::timestamptz, sqlc.arg(cursor_id)::uuid))
ORDER BY u.created_at DESC, u.id DESC
LIMIT sqlc.arg(row_limit)::int;

-- name: AdminUserStatusCounts :one
SELECT
    count(*) AS all_users,
    count(*) FILTER (WHERE status = 'active') AS active_users,
    count(*) FILTER (WHERE status = 'waitlist') AS waitlist_users,
    count(*) FILTER (WHERE status = 'paused') AS paused_users,
    count(*) FILTER (WHERE status = 'banned') AS banned_users
FROM users
WHERE status <> 'deleted';

-- name: SuggestUserEmails :many
-- A literal prefix as a range, lower <= email < upper (upper is the prefix's successor, computed in Go). ~>=~ and ~<~
-- are the byte-wise operators of users_email_prefix_idx (text_pattern_ops), so the range scan holds under a generic plan.
SELECT id, email
FROM users
WHERE lower(email) ~>=~ sqlc.arg(lower_bound)::text AND lower(email) ~<~ sqlc.arg(upper_bound)::text
  AND status <> 'deleted'
ORDER BY lower(email), id
LIMIT sqlc.arg(row_limit)::int;
