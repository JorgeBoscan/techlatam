-- AI run abuse controls (v1-01): active days for the eligibility gate, admin grants, and the new-account daily cap.
-- Days are UTC dates.

-- name: CountActiveDays :one
SELECT count(*)::int AS days FROM user_active_days WHERE user_id = sqlc.arg(user_id);

-- name: GetAIGrant :one
SELECT user_id, granted_at FROM ai_grants WHERE user_id = sqlc.arg(user_id);

-- name: InsertAIGrant :execrows
-- Granting twice is a no-op; the row count says whether this call created the grant.
INSERT INTO ai_grants (user_id) VALUES (sqlc.arg(user_id)) ON CONFLICT DO NOTHING;

-- name: DeleteAIGrant :execrows
DELETE FROM ai_grants WHERE user_id = sqlc.arg(user_id);

-- name: LockNewAccountCap :exec
-- Serialises "count today's new-account runs, then start one" across requests and instances, so two starts cannot
-- both take the last slot (NFR-004). The key is an arbitrary constant, 7410001, used by no other advisory lock in this
-- codebase. It is a transaction lock: it is released at commit or rollback, so it needs no unlock call.
SELECT pg_advisory_xact_lock(7410001);

-- name: CountNewAccountRunsToday :one
-- AI rankings started today (UTC) by accounts younger than age_days, not counting failed ones (a failed run does not
-- use up the allowance).
SELECT count(*)::int AS runs
FROM ai_rankings r
JOIN users u ON u.id = r.user_id
WHERE r.created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
  AND r.status <> 'failed'
  AND u.created_at > now() - make_interval(days => sqlc.arg(age_days)::int);
