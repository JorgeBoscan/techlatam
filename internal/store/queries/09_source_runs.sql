-- M9 — the per-source ingestion run record (ARCHITECTURE §6.2).

-- StartSourceRun opens this source's part of a run. It upserts, so the
-- second day's run reuses the row, and it clears finished_at, the error and
-- all four counts, so yesterday's tally is never read as today's.
-- name: StartSourceRun :exec
INSERT INTO source_runs (source, started_at, finished_at, outcome, error,
                         returned, stored, updated, rejected)
VALUES ($1, $2, NULL, 'ok', NULL, 0, 0, 0, 0)
ON CONFLICT (source) DO UPDATE
SET started_at = EXCLUDED.started_at,
    finished_at = NULL,
    outcome = 'ok',
    error = NULL,
    returned = 0,
    stored = 0,
    updated = 0,
    rejected = 0,
    target_failures = '[]'::jsonb,
    target_failures_more = 0,
    tasks_not_started = 0,
    jobs_unsaved = 0,
    jobs_crashed = 0;

-- FinishSourceRun records the outcome and the tally. A non-'ok' outcome
-- must carry an error: the table's check constraint enforces it. It only
-- finishes the run that opened the row (started_at is that run's own), so a
-- run that was overtaken by a newer one never overwrites the newer run's row.
-- name: FinishSourceRun :exec
UPDATE source_runs
SET finished_at = sqlc.narg('finished_at'),
    outcome = $2,
    error = sqlc.narg('error'),
    returned = $3,
    stored = $4,
    updated = $5,
    rejected = $6,
    target_failures = sqlc.arg('target_failures')::jsonb,
    target_failures_more = sqlc.arg('target_failures_more')::int,
    tasks_not_started = sqlc.arg('tasks_not_started')::int,
    jobs_unsaved = sqlc.arg('jobs_unsaved')::int,
    jobs_crashed = sqlc.arg('jobs_crashed')::int
WHERE source = $1 AND started_at = sqlc.arg('started_at');

-- MarkSourceSkipped records that a run skipped this source: it had already
-- finished ok that UTC day. Nothing else in the row changes.
-- name: MarkSourceSkipped :exec
UPDATE source_runs SET last_skipped_at = $2 WHERE source = $1;

-- GetSourceRunFailures is the failed targets of a source's last run (v1-25). target_failures is null for a run
-- recorded before the column existed.
-- name: GetSourceRunFailures :one
SELECT started_at, target_failures, target_failures_more, tasks_not_started, jobs_unsaved, jobs_crashed
FROM source_runs
WHERE source = $1;

-- name: GetSourceRun :one
SELECT source, started_at, finished_at, outcome, error,
       returned, stored, updated, rejected, last_skipped_at, target_failures, target_failures_more,
       tasks_not_started, jobs_unsaved, jobs_crashed
FROM source_runs
WHERE source = $1;

-- ListSourceRuns answers "is collection decaying?" for every enabled
-- source at once (NFR-014).
-- name: ListSourceRuns :many
SELECT source, started_at, finished_at, outcome, error,
       returned, stored, updated, rejected, last_skipped_at, target_failures, target_failures_more,
       tasks_not_started, jobs_unsaved, jobs_crashed
FROM source_runs
ORDER BY source;

-- LastJobsRefresh is when any source last finished a run that went well; null before the first one (v0-15).
-- name: LastJobsRefresh :one
SELECT max(finished_at)::timestamptz AS refreshed_at
FROM source_runs
WHERE outcome = 'ok';
