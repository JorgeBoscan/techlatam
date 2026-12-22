-- The monthly AI run (F12, v0-42): the usage ledger, the rankings, consent and the subject-key purge. Months are UTC
-- calendar months everywhere, the same as AiSpendThisMonth.

-- name: InsertAIUsage :exec
-- One row per model call, successful or not. user_id and ai_ranking_id are looked up, so a user or a ranking deleted
-- while the call ran leaves a NULL reference instead of losing the row (the spend still counts).
INSERT INTO ai_usage (
    id, user_id, purpose, model, input_tokens, output_tokens, cost_usd, subject_key, ai_ranking_id, succeeded
) VALUES (
    sqlc.arg(id),
    (SELECT u.id FROM users u WHERE u.id = sqlc.narg(user_id)::uuid),
    sqlc.arg(purpose), sqlc.arg(model),
    sqlc.arg(input_tokens)::int, sqlc.arg(output_tokens)::int, sqlc.arg(cost_usd)::float8,
    sqlc.narg(subject_key)::bytea,
    (SELECT r.id FROM ai_rankings r WHERE r.id = sqlc.narg(ai_ranking_id)::uuid),
    sqlc.arg(succeeded)
);

-- name: CountAIRunsThisMonth :one
-- The monthly allowance: successful rankings of one person this month, by subject key (not by user id, so a deleted
-- and recreated account counts the same). Failed attempts and CV readings never count.
SELECT count(*)::int AS runs
FROM ai_usage
WHERE subject_key = sqlc.arg(subject_key)::bytea
  AND purpose = 'ai_rank'
  AND succeeded
  AND created_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: CountCVReadsSince :one
-- The onboarding read cap: successful CV reads of one person (any read purpose cv_read) at or after since, by subject
-- key so a deleted and recreated account counts the same. Served by ai_usage(subject_key, created_at).
SELECT count(*)::int AS reads
FROM ai_usage
WHERE subject_key = sqlc.arg(subject_key)::bytea
  AND purpose = 'cv_read'
  AND succeeded
  AND created_at >= sqlc.arg(since)::timestamptz;

-- name: PurgeAISubjectKeys :execrows
-- Abuse prevention keeps the key only until the end of the month: rows of past months lose it.
UPDATE ai_usage SET subject_key = NULL
WHERE subject_key IS NOT NULL
  AND created_at < date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: PurgeAIRankingSubjectKeys :execrows
-- The same for the rankings' own copy of the key (it is kept after a ranking finishes so the ledger rows of its calls
-- take it from here).
UPDATE ai_rankings SET subject_key = NULL
WHERE subject_key IS NOT NULL AND status <> 'running'
  AND created_at < date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: InsertAIRanking :one
-- A ranking that is about to run. output_json stays an empty object until it finishes.
INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model, status, subject_key)
VALUES (
    sqlc.arg(id), sqlc.arg(user_id), (date_trunc('month', now() AT TIME ZONE 'UTC'))::date, sqlc.arg(input_job_ids)::uuid[],
    '{}'::jsonb, sqlc.arg(model), 'running', sqlc.arg(subject_key)::bytea
)
RETURNING *;

-- name: GetAIRankingByID :one
-- The ranking job's read: it has no user, only the id it was started with.
SELECT * FROM ai_rankings WHERE id = sqlc.arg(id);

-- name: GetAIRankingForUser :one
SELECT * FROM ai_rankings WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: LatestAIRankingThisMonth :one
SELECT * FROM ai_rankings
WHERE user_id = sqlc.arg(user_id) AND month = (date_trunc('month', now() AT TIME ZONE 'UTC'))::date
ORDER BY created_at DESC
LIMIT 1;

-- name: FailStaleAIRanking :one
-- The poll's timeout: a ranking still running after sqlc.arg(max_age_seconds) seconds is failed (no sweeper).
UPDATE ai_rankings
SET status = 'failed', error_code = 'timeout', finished_at = now()
WHERE id = sqlc.arg(id) AND status = 'running'
  AND created_at < now() - make_interval(secs => sqlc.arg(max_age_seconds)::float8)
RETURNING *;

-- name: FinishAIRanking :execrows
UPDATE ai_rankings
SET status = 'done', output_json = sqlc.arg(output_json)::jsonb, finished_at = now()
WHERE id = sqlc.arg(id) AND status = 'running';

-- name: FailAIRanking :execrows
UPDATE ai_rankings
SET status = 'failed', error_code = sqlc.arg(error_code), finished_at = now()
WHERE id = sqlc.arg(id) AND status = 'running';

-- name: VoteAIRanking :execrows
-- Only the owner, and only during the ranking's own month.
UPDATE ai_rankings SET vote = sqlc.arg(vote)
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)
  AND month = (date_trunc('month', now() AT TIME ZONE 'UTC'))::date;

-- name: LatestAIRunConsent :one
SELECT granted, text_version, created_at FROM consents
WHERE user_id = sqlc.arg(user_id) AND purpose = 'ai_run'
ORDER BY created_at DESC
LIMIT 1;

-- name: InsertAIRunConsent :exec
INSERT INTO consents (id, user_id, purpose, granted, text_version)
VALUES (sqlc.arg(id), sqlc.arg(user_id), 'ai_run', sqlc.arg(granted), sqlc.arg(text_version));

-- name: DeleteCVContents :exec
DELETE FROM cv_contents WHERE user_id = sqlc.arg(user_id);
