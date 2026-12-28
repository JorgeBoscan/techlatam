-- The job list reads the shared, user-independent part of ListRankableJobs once per change of the set (v1-76,
-- docs/DECISIONS.md), and the caller's own state on every call.

-- ListSharedRankableJobs is ListRankableJobs without the caller and slimmed for the cache (v1-76 T019): the same rows
-- and the columns the ranking, the filters and the sort read. The company name, the place text and the sources document
-- are left out (nothing ranks or filters on them; ListSharedJobDetails reads them for the page's jobs), and the per-field
-- "origin" strings are cut from the features (the scorer and the filters never read them; the page's jobs get the full
-- features from ListSharedJobDetails). The origin is a string value of an "origin" key, in jsonb text form: after a comma
-- (every place it occurs but one), before one, or alone. The set's change mark is computed by the same statement, so the
-- rows and their mark come from one snapshot; the mark still hashes the place text and the company name and carries
-- f.xmin, which every rewrite of the features, eligibility or sources changes (see SharedRankableJobsMark).
-- name: ListSharedRankableJobs :many
SELECT j.id,
       COALESCE(j.title, '')::text AS title,
       COALESCE(j.summary, '')::text AS summary,
       j.posted_at,
       j.first_seen_at,
       regexp_replace(
           regexp_replace(
               regexp_replace(f.features_json::text, ', "origin": "(?:[^"\\]|\\.)*"', '', 'g'),
               '"origin": "(?:[^"\\]|\\.)*", ', '', 'g'),
           '"origin": "(?:[^"\\]|\\.)*"', '', 'g')::jsonb AS features_json,
       f.eligibility_json,
       (count(*) OVER ())::bigint AS mark_count,
       (sum(hashtextextended(
           ROW(j.id, j.title, j.summary, j.location_text, j.posted_at, j.first_seen_at, c.name, f.xmin, f.parsed_at)::text,
           0)) OVER ())::text AS mark_sum
FROM jobs AS j
JOIN job_features AS f ON f.job_id = j.id
LEFT JOIN companies AS c ON c.id = j.company_id
WHERE j.status = 'open'
  AND j.skip_reason IS NULL
  AND f.rules_version IS NOT NULL;

-- ListSharedJobDetails is what a page shows of its jobs and the cached set does not hold: the place text, the company
-- name, the full features (with their origins) and the sources document, by job id, with the visibility rules of the
-- list (a job the settings skipped, or never parsed, is not found). It deliberately has no status = 'open' filter: a
-- job that closed after the cached set was read still shows its details, which is the same staleness the cached set
-- itself has inside the 30 second mark window (and before the slim load, when the whole row came with it).
-- name: ListSharedJobDetails :many
SELECT j.id,
       COALESCE(j.location_text, '')::text AS location,
       COALESCE(c.name, '')::text AS company_name,
       f.features_json,
       f.sources_json
FROM jobs AS j
JOIN job_features AS f ON f.job_id = j.id
LEFT JOIN companies AS c ON c.id = j.company_id
WHERE j.id = ANY(@ids::uuid[])
  AND j.skip_reason IS NULL
  AND f.rules_version IS NOT NULL;

-- SharedRankableJobsMark is the change mark of ListSharedRankableJobs alone: one row of about 30 bytes. It hashes
-- the fields the list shows (a bookkeeping write such as last_seen_at does not change it) and f.xmin with
-- f.parsed_at, which every rewrite of the features, eligibility or sources writes. A job entering or leaving the set
-- changes the count. An empty set is count 0 and sum '0', as the window form's caller reads it.
-- name: SharedRankableJobsMark :one
SELECT count(*)::bigint AS mark_count,
       COALESCE(sum(hashtextextended(
           ROW(j.id, j.title, j.summary, j.location_text, j.posted_at, j.first_seen_at, c.name, f.xmin, f.parsed_at)::text,
           0)), 0)::text AS mark_sum
FROM jobs AS j
JOIN job_features AS f ON f.job_id = j.id
LEFT JOIN companies AS c ON c.id = j.company_id
WHERE j.status = 'open'
  AND j.skip_reason IS NULL
  AND f.rules_version IS NOT NULL;

-- ListUserJobStates is the caller's own status on every job they have a row for. status can be null: the row still
-- means "not new" (has_user_row).
-- name: ListUserJobStates :many
SELECT job_id, status, discard_reason
FROM user_jobs
WHERE user_id = $1;

-- ListUserHiddenJobs is the jobs the caller reported as closed or wrong-location: gone from their lists, only theirs
-- (v0-22, FR-007).
-- name: ListUserHiddenJobs :many
SELECT job_id
FROM job_reports
WHERE user_id = $1 AND problem IN ('closed', 'location');

-- GetRankableJobID says whether a job is one a user can act on: parsed and not skipped, open or closed. It is the
-- row GetRankableJob finds, without the job's text and JSON, for a caller that only needs to know it exists.
-- name: GetRankableJobID :one
SELECT j.id
FROM jobs AS j
JOIN job_features AS f ON f.job_id = j.id
WHERE j.id = $1
  AND j.skip_reason IS NULL
  AND f.rules_version IS NOT NULL;
