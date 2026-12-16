-- Mission admin-totp (1.4.0): the admin's second factor. Times come in as parameters (the service's clock), so the
-- window, the lock and the 12 hours are testable. The secret is only ever the sealed value; session ids only as a hash.

-- GetSecondFactorState is the admin guard's one round trip per request: whether the admin has a factor (no row: none),
-- whether it is confirmed, whether it is locked, and whether this session has a live verification.
-- name: GetSecondFactorState :one
SELECT f.confirmed_at,
       f.locked_until,
       EXISTS (
           SELECT 1 FROM admin_verified_sessions AS s
           WHERE s.user_id = f.user_id
             AND s.session_hash = sqlc.arg(session_hash)
             AND s.expires_at > sqlc.arg(now)
       ) AS session_live
FROM admin_second_factors AS f
WHERE f.user_id = sqlc.arg(user_id);

-- name: GetSecondFactor :one
SELECT * FROM admin_second_factors WHERE user_id = $1;

-- UpsertPendingFactor starts or restarts an enrolment. A confirmed factor is never replaced (no row comes back), and a
-- restart keeps failed_count, locked_until and last_step: restarting is not a way round the lock or the replay guard.
-- name: UpsertPendingFactor :one
INSERT INTO admin_second_factors (user_id, secret_sealed)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE
SET secret_sealed = EXCLUDED.secret_sealed
WHERE admin_second_factors.confirmed_at IS NULL
RETURNING user_id;

-- AcceptStep takes a correct code once. It matches only when the step is later than the last accepted one (a replay,
-- even a concurrent one, finds no row) and the factor is not locked. With confirm it needs a pending factor and
-- activates it; without, it needs an active one. A hit resets the wrong-code count.
-- name: AcceptStep :one
UPDATE admin_second_factors
SET last_step = sqlc.arg(step),
    failed_count = 0,
    locked_until = NULL,
    confirmed_at = COALESCE(confirmed_at, sqlc.arg(now))
WHERE user_id = sqlc.arg(user_id)
  AND last_step < sqlc.arg(step)
  AND (locked_until IS NULL OR locked_until <= sqlc.arg(now))
  AND (confirmed_at IS NULL) = sqlc.arg(confirm)::boolean
RETURNING user_id;

-- RecordFailure counts one wrong code. At max_failures it locks for lock_for and starts the count again. No row: the
-- factor is gone or already locked.
-- name: RecordFailure :one
UPDATE admin_second_factors
SET failed_count = CASE WHEN failed_count + 1 >= sqlc.arg(max_failures)::int THEN 0 ELSE failed_count + 1 END,
    locked_until = CASE
        WHEN failed_count + 1 >= sqlc.arg(max_failures)::int THEN sqlc.arg(now)::timestamptz + sqlc.arg(lock_for)::interval
        ELSE locked_until
    END
WHERE user_id = sqlc.arg(user_id)
  AND (locked_until IS NULL OR locked_until <= sqlc.arg(now))
RETURNING failed_count, locked_until;

-- name: DeleteExpiredVerifiedSessions :exec
DELETE FROM admin_verified_sessions WHERE user_id = $1 AND expires_at <= $2;

-- name: InsertVerifiedSession :exec
INSERT INTO admin_verified_sessions (user_id, session_hash, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, session_hash) DO UPDATE SET expires_at = EXCLUDED.expires_at;

-- DeleteSecondFactorByEmail is the maintainer reset: the factor and (by cascade) every verified session of that admin.
-- name: DeleteSecondFactorByEmail :one
DELETE FROM admin_second_factors
WHERE user_id = (SELECT id FROM users WHERE lower(email) = lower($1))
RETURNING user_id;

-- One audit row for a second-factor change. An HTTP change has the admin's user id; the CLI reset has an actor and the
-- target's user id only in target_id.
-- name: InsertSecondFactorAudit :exec
INSERT INTO admin_audit (id, admin_user_id, actor, action, target_type, target_id, reason, details_json)
VALUES (gen_random_uuid(), sqlc.narg('admin_user_id'), sqlc.arg('actor'), sqlc.arg('action'), 'admin_second_factor',
        sqlc.arg('target_id'), sqlc.arg('reason'), sqlc.arg('details_json'));

-- GetMCPAdminAccount is the admin MCP tool's one read per call: the account's stored email, whether it still has a
-- confirmed factor, and whether this connection (token_id) was approved from a code-verified admin session. A token that
-- is revoked, another user's, or a personal token never carries the grant.
-- name: GetMCPAdminAccount :one
SELECT u.email,
       EXISTS (
           SELECT 1 FROM admin_second_factors AS f WHERE f.user_id = u.id AND f.confirmed_at IS NOT NULL
       ) AS factor_confirmed,
       EXISTS (
           SELECT 1 FROM api_tokens AS t
           WHERE t.id = sqlc.arg(token_id)
             AND t.user_id = u.id
             AND t.client_id IS NOT NULL
             AND t.revoked_at IS NULL
             AND t.admin_second_factor
       ) AS grant_verified
FROM users AS u
WHERE u.id = sqlc.arg(user_id);
