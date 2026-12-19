-- M6 — aggregates. Shape proved: a composite-key lookup on the public,
-- aggregates-only table. Proves generation only, not a feature (C-002).

-- name: GetCountryStats :one
SELECT date, country, stats_json
FROM country_stats
WHERE date = $1 AND country = $2;

-- v1-41 (F2): off_sources and off_companies ('source/board') are what an admin switched off or disabled and the data
-- repo does not hold yet; their jobs are left out of every public count at once.
-- Coverage page (PRD F9). Every query carries the visibility predicate
-- literally (visibility_test.go scans for it) and never reads added_jobs (F18).

-- name: CountCoverageByCompany :many
-- Active companies only. Two active companies with one name merge into one
-- row: acceptable for a public count of open jobs.
SELECT c.name, count(*) AS open_jobs
FROM jobs j
JOIN companies c ON c.id = j.company_id
WHERE j.status = 'open' AND j.missed_runs = 0 AND j.skip_reason IS NULL
  AND c.status = 'active'
  AND NOT (j.source = ANY(sqlc.arg('off_sources')::text[]))
  AND NOT (coalesce(c.source || '/' || c.board, '') = ANY(sqlc.arg('off_companies')::text[]))
GROUP BY c.name
ORDER BY open_jobs DESC, c.name;

-- name: CountCoverageBySource :many
-- Every source (ATS site or board) with a job counted in the total, so the
-- rows sum to it. A job under an ATS source is also counted under its company.
SELECT j.source, count(*) AS open_jobs
FROM jobs j
LEFT JOIN companies c ON c.id = j.company_id
WHERE j.status = 'open' AND j.missed_runs = 0 AND j.skip_reason IS NULL
  AND (c.status = 'active' OR j.source = ANY(sqlc.arg('board_keys')::text[]))
  AND NOT (j.source = ANY(sqlc.arg('off_sources')::text[]))
  AND NOT (coalesce(c.source || '/' || c.board, '') = ANY(sqlc.arg('off_companies')::text[]))
GROUP BY j.source
ORDER BY open_jobs DESC, j.source;

-- name: CountCoverageTotal :one
-- Each job once: its company is active, or its source is an enabled board.
SELECT count(*)
FROM jobs j
LEFT JOIN companies c ON c.id = j.company_id
WHERE j.status = 'open' AND j.missed_runs = 0 AND j.skip_reason IS NULL
  AND (c.status = 'active' OR j.source = ANY(sqlc.arg('board_keys')::text[]))
  AND NOT (j.source = ANY(sqlc.arg('off_sources')::text[]))
  AND NOT (coalesce(c.source || '/' || c.board, '') = ANY(sqlc.arg('off_companies')::text[]));

-- name: ListCountryStatsJobs :many
-- Country pages (PRD F19): one row per job counted on the Coverage page (its
-- company is active, or its source is an enabled board) whose eligibility is
-- `eligible`. Only what the aggregates need: the company name, the eligibility
-- and the parsed features; never a title, summary or link.
SELECT c.name AS company, jf.eligibility_json, jf.features_json
FROM jobs j
JOIN job_features jf ON jf.job_id = j.id
LEFT JOIN companies c ON c.id = j.company_id
WHERE j.status = 'open' AND j.missed_runs = 0 AND j.skip_reason IS NULL
  AND (c.status = 'active' OR j.source = ANY(sqlc.arg('board_keys')::text[]))
  AND NOT (j.source = ANY(sqlc.arg('off_sources')::text[]))
  AND NOT (coalesce(c.source || '/' || c.board, '') = ANY(sqlc.arg('off_companies')::text[]))
  AND jf.eligibility_json ->> 'status' = 'eligible';
