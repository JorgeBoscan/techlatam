-- CV tailoring (F22, v1-37). A tailorings row holds a hash, never content (00007); the monthly allowance is counted from
-- the spend ledger (ai_usage), which a consent withdrawal leaves in place, so withdraw then re-grant stays limited.

-- name: CountTailoringsThisMonth :one
-- The monthly allowance: successful tailorings of one person this month, by subject key (the same key and month window
-- as CountAIRunsThisMonth). Failed attempts never count.
SELECT count(*)::int AS tailorings
FROM ai_usage
WHERE subject_key = sqlc.arg(subject_key)::bytea
  AND purpose = 'tailoring'
  AND succeeded
  AND created_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: InsertTailoring :exec
-- Exactly one of job_id and added_job_id is set (tailorings_one_job_check).
INSERT INTO tailorings (id, user_id, job_id, added_job_id, content_hash)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.narg(job_id)::uuid, sqlc.narg(added_job_id)::uuid, sqlc.arg(content_hash));

-- name: DeleteTailorings :exec
-- The data of the tailoring purpose, deleted when its consent is withdrawn.
DELETE FROM tailorings WHERE user_id = sqlc.arg(user_id);

-- name: LatestTailoringConsent :one
SELECT granted, text_version, created_at FROM consents
WHERE user_id = sqlc.arg(user_id) AND purpose = 'tailoring'
ORDER BY created_at DESC
LIMIT 1;

-- name: InsertTailoringConsent :exec
INSERT INTO consents (id, user_id, purpose, granted, text_version)
VALUES (sqlc.arg(id), sqlc.arg(user_id), 'tailoring', sqlc.arg(granted), sqlc.arg(text_version));

-- name: TryLockTailoring :one
-- Serialises one person's tailorings, from the allowance check to the ledger write, so parallel ones cannot all pass
-- the limit. A transaction-level advisory lock that is only tried, never waited for: false means another tailoring of
-- the person is in progress. It holds no row, so the ledger's own writes are never blocked by it; held until the
-- transaction ends.
SELECT pg_try_advisory_xact_lock(hashtextextended('tailoring:' || sqlc.arg(user_id)::text, 0)) AS locked;
