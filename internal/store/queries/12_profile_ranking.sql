-- Mission v0-04: the profile and its history, and the job reads the scorer ranks.
-- (File number 12: 10 is taken by two parallel missions, 11 is left free.)

-- GetProfileState reads one user's whole profile row, with the dates the 30-day rule needs.
-- name: GetProfileState :one
SELECT user_id, cv_json, prefs_json, schema_version, cv_uploaded_at, correction_until, next_cv_upload_at, updated_at, source
FROM profiles
WHERE user_id = $1;

-- GetProfileStateForUpdate is the same read inside a transaction that is about to write: it locks the row, so
-- two saves by one user cannot both pass the 30-day rule.
-- name: GetProfileStateForUpdate :one
SELECT user_id, cv_json, prefs_json, schema_version, cv_uploaded_at, correction_until, next_cv_upload_at, updated_at, source
FROM profiles
WHERE user_id = $1
FOR UPDATE;

-- UpsertProfile creates or replaces the profile row. The caller decides every date (the pure rule in
-- internal/profile); this only stores them. A NULL source (the preferences write) keeps the stored one.
-- The first save also stamps users.onboarded_at (v1-24 funnel), once.
-- name: UpsertProfile :exec
WITH o AS (
    UPDATE users SET onboarded_at = now() WHERE id = $1 AND onboarded_at IS NULL
)
INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version, cv_uploaded_at, correction_until,
                      next_cv_upload_at, source, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, sqlc.narg('source'), now())
ON CONFLICT (user_id) DO UPDATE
SET cv_json = EXCLUDED.cv_json,
    prefs_json = EXCLUDED.prefs_json,
    schema_version = EXCLUDED.schema_version,
    cv_uploaded_at = EXCLUDED.cv_uploaded_at,
    correction_until = EXCLUDED.correction_until,
    next_cv_upload_at = EXCLUDED.next_cv_upload_at,
    source = COALESCE(EXCLUDED.source, profiles.source),
    updated_at = now();

-- InsertProfileHistory appends one accepted CV part. Always in the same transaction as the UpsertProfile it
-- belongs to.
-- name: InsertProfileHistory :exec
INSERT INTO profile_history (id, user_id, cv_json, schema_version)
VALUES ($1, $2, $3, $4);

-- Production no longer calls ListRankableJobs: the job list reads the shared part once per change
-- (43_rankable_shared.sql, v1-76). It stays as the oracle of the equivalence test in internal/jobs.
-- ListRankableJobs returns every open job that has been parsed, with what the scorer reads and the signed-in
-- user's own state for it. A job with no parse (null rules_version) is left out: nothing to rank. The company is
-- null for a job-board posting, the title and summary can be null; all three come back as text. has_user_row
-- says whether the user has ever set a status on the job ("new" = no row).
-- name: ListRankableJobs :many
SELECT j.id,
       COALESCE(j.title, '')::text AS title,
       COALESCE(j.summary, '')::text AS summary,
       COALESCE(j.location_text, '')::text AS location,
       j.posted_at,
       j.first_seen_at,
       COALESCE(c.name, '')::text AS company_name,
       f.features_json,
       f.eligibility_json,
       f.sources_json,
       uj.status AS user_status,
       uj.discard_reason,
       (uj.user_id IS NOT NULL)::bool AS has_user_row
FROM jobs AS j
JOIN job_features AS f ON f.job_id = j.id
LEFT JOIN companies AS c ON c.id = j.company_id
LEFT JOIN user_jobs AS uj ON uj.job_id = j.id AND uj.user_id = $1
WHERE j.status = 'open'
  AND j.skip_reason IS NULL -- a job the settings skip is never shown (v0-09)
  AND f.rules_version IS NOT NULL
  -- a job this user reported as closed or wrong-location leaves their lists; only theirs (v0-22, FR-007)
  AND NOT EXISTS (
      SELECT 1 FROM job_reports AS r
      WHERE r.user_id = $1 AND r.job_id = j.id AND r.problem IN ('closed', 'location')
  );

-- GetRankableJob is the same row for one job id, whatever its status, so the caller can tell a closed job from
-- an unknown one.
-- name: GetRankableJob :one
SELECT j.id,
       j.status AS job_status,
       COALESCE(j.title, '')::text AS title,
       COALESCE(j.summary, '')::text AS summary,
       COALESCE(j.location_text, '')::text AS location,
       j.posted_at,
       j.first_seen_at,
       COALESCE(c.name, '')::text AS company_name,
       f.features_json,
       f.eligibility_json,
       f.sources_json,
       j.application_questions_json,
       uj.status AS user_status,
       uj.discard_reason,
       (uj.user_id IS NOT NULL)::bool AS has_user_row,
       -- when this user reported the job (F14); one report per user per job
       (SELECT r.created_at FROM job_reports AS r WHERE r.user_id = $1 AND r.job_id = j.id)::timestamptz AS reported_at
FROM jobs AS j
JOIN job_features AS f ON f.job_id = j.id
LEFT JOIN companies AS c ON c.id = j.company_id
LEFT JOIN user_jobs AS uj ON uj.job_id = j.id AND uj.user_id = $1
WHERE j.id = $2
  AND j.skip_reason IS NULL -- a skipped job is not found, as if unknown (v0-09)
  AND f.rules_version IS NOT NULL;
