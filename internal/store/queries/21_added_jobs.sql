-- Mission v0-24: added jobs (F18). Private to one user: EVERY statement here filters on user_id, none joins or
-- unions the shared jobs table (migration 00005's comment forbids it), and the shared ranking reads
-- (12_profile_ranking.sql) are untouched. The two Rankable queries return the column list of ListRankableJobs, so
-- internal/jobs ranks both the same way; the source is built here from the stored link and domain, and the stored
-- link is never fetched.

-- InsertAddedJob stores one added job. created_at is passed in, so the daily count and the row use one clock.
-- name: InsertAddedJob :one
INSERT INTO added_jobs (id, user_id, url, site_domain, company, title, location_text, salary_text, notes,
                        features_json, eligibility_json, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
RETURNING *;

-- LockUser serialises one user's capped writes (added jobs, job reports), so two parallel ones cannot both pass a
-- limit check. Held until the transaction ends.
-- name: LockUser :exec
SELECT 1 FROM users WHERE id = $1 FOR UPDATE;

-- CountAddedJobs is the user's adds since a moment (today) and in total.
-- name: CountAddedJobs :one
SELECT (count(*) FILTER (WHERE created_at >= sqlc.arg(since)))::int AS today,
       count(*)::int AS total
FROM added_jobs
WHERE user_id = sqlc.arg(user_id);

-- ListRankableAddedJobs is the owner's added jobs in the shape of ListRankableJobs. The summary is the owner's
-- own notes cut to the display limit (500); no one else ever reads them.
-- name: ListRankableAddedJobs :many
SELECT id,
       COALESCE(title, '')::text AS title,
       left(COALESCE(notes, ''), 500)::text AS summary,
       COALESCE(location_text, '')::text AS location,
       created_at AS posted_at,
       created_at AS first_seen_at,
       COALESCE(company, '')::text AS company_name,
       features_json,
       eligibility_json,
       jsonb_build_object(
           'type', 'user_added',
           'name', COALESCE(site_domain, ''),
           'attribution', 'Added by you',
           'url', url,
           'retrieved_at', to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
       ) AS sources_json,
       status AS user_status,
       discard_reason,
       (status IS NOT NULL)::bool AS has_user_row
FROM added_jobs
WHERE user_id = $1;

-- GetRankableAddedJob is the same row for one of the owner's added jobs.
-- name: GetRankableAddedJob :one
SELECT id,
       COALESCE(title, '')::text AS title,
       left(COALESCE(notes, ''), 500)::text AS summary,
       COALESCE(location_text, '')::text AS location,
       created_at AS posted_at,
       created_at AS first_seen_at,
       COALESCE(company, '')::text AS company_name,
       features_json,
       eligibility_json,
       jsonb_build_object(
           'type', 'user_added',
           'name', COALESCE(site_domain, ''),
           'attribution', 'Added by you',
           'url', url,
           'retrieved_at', to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
       ) AS sources_json,
       status AS user_status,
       discard_reason,
       (status IS NOT NULL)::bool AS has_user_row
FROM added_jobs
WHERE user_id = $1
  AND id = $2;

-- SetAddedJobStatus sets the owner's status (NULL = new) and discard reason; one row affected means it was theirs.
-- name: SetAddedJobStatus :execrows
UPDATE added_jobs
SET status = $3,
    discard_reason = $4,
    updated_at = now()
WHERE user_id = $1
  AND id = $2;

-- DeleteAddedJobsForUser removes every job the user added (v0-30 admin reset). Kept here: this is the one query file
-- that may name added_jobs (F18), so the reset query in 24_account_reset.sql calls nothing on it.
-- name: DeleteAddedJobsForUser :exec
DELETE FROM added_jobs WHERE user_id = $1;
