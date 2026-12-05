-- M11 -- skipped jobs (mission v0-09, WP07). A job a setting removes is stored
-- with its skip_reason and shown nowhere but here and in the re-check.

-- The company key a job's settings are looked up by: the board name for an
-- ATS job, the employer name for a board job.
-- name: GetCompanyBoard :one
SELECT board
FROM companies
WHERE id = $1;

-- The stored eligibility of one job, read when an unchanged posting is judged
-- again under a new settings set. No row, or a null document, means unknown.
-- name: GetJobEligibility :one
SELECT eligibility_json
FROM job_features
WHERE job_id = $1;

-- Rewrites only the settings verdict of one job (never the posting itself).
-- name: SetJobSkip :exec
UPDATE jobs
SET skip_reason = sqlc.narg('skip_reason'),
    settings_set_id = $2
WHERE id = $1;

-- Admin only: the skipped open jobs, optionally narrowed by job site, company
-- (its board name, or its name ignoring case) and setting.
-- name: ListSkippedJobs :many
SELECT j.source,
       COALESCE(c.name, '')::text AS company,
       COALESCE(j.title, '')::text AS title,
       COALESCE(j.skip_reason ->> 'setting', '')::text AS setting,
       COALESCE(j.skip_reason ->> 'layer', '')::text AS layer,
       COALESCE(j.skip_reason ->> 'value', '')::text AS value
FROM jobs AS j
LEFT JOIN companies AS c ON c.id = j.company_id
WHERE j.skip_reason IS NOT NULL
  AND j.status = 'open'
  AND (sqlc.narg('site')::text IS NULL OR j.source = sqlc.narg('site')::text)
  AND (sqlc.narg('company')::text IS NULL
       OR c.board = sqlc.narg('company')::text
       OR lower(c.name) = lower(sqlc.narg('company')::text))
  AND (sqlc.narg('setting')::text IS NULL OR j.skip_reason ->> 'setting' = sqlc.narg('setting')::text)
ORDER BY j.source, c.name, j.title, j.id
LIMIT sqlc.arg('row_limit')::int;

-- Admin only: the same jobs counted per setting, layer, job site and company.
-- name: CountSkippedJobs :many
SELECT COALESCE(j.skip_reason ->> 'setting', '')::text AS setting,
       COALESCE(j.skip_reason ->> 'layer', '')::text AS layer,
       j.source,
       COALESCE(c.name, '')::text AS company,
       count(*)::bigint AS jobs
FROM jobs AS j
LEFT JOIN companies AS c ON c.id = j.company_id
WHERE j.skip_reason IS NOT NULL
  AND j.status = 'open'
  AND (sqlc.narg('site')::text IS NULL OR j.source = sqlc.narg('site')::text)
  AND (sqlc.narg('company')::text IS NULL
       OR c.board = sqlc.narg('company')::text
       OR lower(c.name) = lower(sqlc.narg('company')::text))
  AND (sqlc.narg('setting')::text IS NULL OR j.skip_reason ->> 'setting' = sqlc.narg('setting')::text)
GROUP BY 1, 2, 3, 4
ORDER BY jobs DESC, 1, 2, 3, 4;
