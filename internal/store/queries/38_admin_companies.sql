-- The admin "Companies and sources" page (v1-41): the companies of the ATS sites with their job counts, and the audit
-- trail of one-company Checks, whose cooldown and state are read from it (as the source re-runs, 31_source_rerun.sql).

-- name: AdminCompanies :many
-- Every company row of an ATS site. A job board's employer rows (source is a board key) are not companies of the page.
SELECT id, name, source, board, discovered_via, last_ok_at, fail_streak, last_failed_at
FROM companies
WHERE source = ANY(sqlc.arg(ats_keys)::text[])
ORDER BY name, source, board;

-- name: AdminCompanyByTarget :one
SELECT id, name, source, board, discovered_via, last_ok_at, fail_streak, last_failed_at
FROM companies
WHERE source = sqlc.arg(source)::text AND board = sqlc.arg(board)::text;

-- name: AdminCompanyJobCounts :many
-- The visible open jobs per company and the LATAM-eligible ones among them (the same test as the country pages).
SELECT j.company_id AS company_id,
       count(*) AS total,
       count(*) FILTER (WHERE jf.eligibility_json ->> 'status' = 'eligible') AS latam
FROM jobs j
LEFT JOIN job_features jf ON jf.job_id = j.id
WHERE j.status = 'open' AND j.missed_runs = 0 AND j.skip_reason IS NULL AND j.company_id IS NOT NULL
GROUP BY j.company_id;

-- name: LastCompanyChecks :many
-- The last accepted Check per target ('company.check', target_type 'company', target_id 'site/board').
SELECT target_id AS target, max(created_at)::timestamptz AS last_at
FROM admin_audit
WHERE action = 'company.check' AND target_type = 'company' AND target_id IS NOT NULL
GROUP BY target_id;

-- name: LastCompanyCheck :one
-- No row is pgx.ErrNoRows: the company was never checked by hand.
SELECT max(created_at)::timestamptz AS last_at
FROM admin_audit
WHERE action = 'company.check' AND target_type = 'company' AND target_id = sqlc.arg(target)::text
HAVING count(*) > 0;
