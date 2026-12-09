-- Mission v0-22: job reports (F14) and their admin review. The Apply kit itself is computed, not stored.

-- CreateJobReport stores one report with the job as it looked at that moment. status starts 'open'. The note
-- column is no longer written (maintainer, 2026-12-07); a second report by the same user on the same job violates
-- job_reports_user_job_key.
-- name: CreateJobReport :one
INSERT INTO job_reports (id, user_id, job_id, problem, parsed_snapshot_json, status)
VALUES ($1, $2, $3, $4, $5, 'open')
RETURNING id;

-- CountUserReportsSince counts one user's reports from a moment on; the daily cap reads it.
-- name: CountUserReportsSince :one
SELECT count(*)::int FROM job_reports WHERE user_id = $1 AND created_at >= $2;

-- ListReportGroups returns the reports in the given statuses grouped by job: how many, the first date, the most
-- frequent problem, the latest snapshot, and the job as it is now (null when the job is gone). A job can be in
-- both tabs when it was reported again after being resolved; each tab counts only its own reports.
-- name: ListReportGroups :many
WITH g AS (
    SELECT r.job_id,
           count(*)::int AS reports,
           min(r.created_at)::timestamptz AS first_reported_at,
           mode() WITHIN GROUP (ORDER BY r.problem)::text AS problem,
           (array_agg(r.status ORDER BY r.created_at DESC))[1]::text AS status,
           (array_agg(r.parsed_snapshot_json ORDER BY r.created_at DESC))[1]::jsonb AS snapshot_json
    FROM job_reports AS r
    WHERE r.status = ANY(@statuses::text[])
    GROUP BY r.job_id
)
SELECT g.job_id, g.reports, g.first_reported_at, g.problem, g.status, g.snapshot_json,
       j.status AS now_status,
       COALESCE(j.title, '')::text AS now_title,
       COALESCE(j.location_text, '')::text AS now_location,
       COALESCE(c.name, '')::text AS now_company,
       f.features_json AS now_features_json,
       f.eligibility_json AS now_eligibility_json,
       f.sources_json AS now_sources_json
FROM g
LEFT JOIN jobs AS j ON j.id = g.job_id
LEFT JOIN companies AS c ON c.id = j.company_id
LEFT JOIN job_features AS f ON f.job_id = g.job_id
ORDER BY g.first_reported_at, g.job_id
LIMIT @max_groups;

-- ResolveJobReports closes every open report on a job and says how many it closed.
-- name: ResolveJobReports :execrows
UPDATE job_reports SET status = @outcome, resolved_at = now() WHERE job_id = @job_id AND status = 'open';
