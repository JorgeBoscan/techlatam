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
    rejected = 0;

-- FinishSourceRun records the outcome and the tally. A non-'ok' outcome
-- must carry an error: the table's check constraint enforces it.
-- name: FinishSourceRun :exec
UPDATE source_runs
SET finished_at = sqlc.narg('finished_at'),
    outcome = $2,
    error = sqlc.narg('error'),
    returned = $3,
    stored = $4,
    updated = $5,
    rejected = $6
WHERE source = $1;

-- name: GetSourceRun :one
SELECT source, started_at, finished_at, outcome, error,
       returned, stored, updated, rejected
FROM source_runs
WHERE source = $1;

-- ListSourceRuns answers "is collection decaying?" for every enabled
-- source at once (NFR-014).
-- name: ListSourceRuns :many
SELECT source, started_at, finished_at, outcome, error,
       returned, stored, updated, rejected
FROM source_runs
ORDER BY source;

-- LastJobsRefresh is when any source last finished a run that went well; null before the first one (v0-15).
-- name: LastJobsRefresh :one
SELECT max(finished_at)::timestamptz AS refreshed_at
FROM source_runs
WHERE outcome = 'ok';
