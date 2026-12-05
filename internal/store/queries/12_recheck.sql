-- M12 -- re-check of the open jobs when a settings set becomes active
-- (mission v0-09, WP07). Reads what is stored, nothing else.

-- One page of the open jobs, with the work mode and countries their stored
-- eligibility holds, in id order. Pass the last id of the previous page (the
-- nil uuid for the first). The excerpt (summary) is the only text there is.
-- name: ListOpenJobsForRecheck :many
SELECT j.id,
       j.source,
       COALESCE(NULLIF(j.employer_id, ''), c.board, '')::text AS company_key,
       COALESCE(j.external_id, '')::text AS external_id,
       COALESCE(j.title, '')::text AS title,
       COALESCE(j.summary, '')::text AS excerpt,
       COALESCE(j.department, '')::text AS department,
       COALESCE(j.language, '')::text AS language,
       j.posted_at,
       j.skip_reason,
       COALESCE(jf.eligibility_json ->> 'work_mode', '')::text AS work_mode,
       COALESCE(jf.eligibility_json -> 'countries', '[]'::jsonb)::jsonb AS countries
FROM jobs AS j
LEFT JOIN companies AS c ON c.id = j.company_id
LEFT JOIN job_features AS jf ON jf.job_id = j.id
WHERE j.status = 'open'
  AND j.id > sqlc.arg('after_id')::uuid
ORDER BY j.id
LIMIT sqlc.arg('page_size')::int;

-- Skip these jobs, each with its own reason document, under the new set.
-- name: SetJobSkipReasons :exec
UPDATE jobs AS j
SET skip_reason = v.reason,
    settings_set_id = sqlc.arg('settings_set_id')::uuid
FROM (SELECT unnest(sqlc.arg('ids')::uuid[]) AS id, unnest(sqlc.arg('reasons')::jsonb[]) AS reason) AS v
WHERE j.id = v.id;

-- These jobs are no longer skipped under the new set.
-- name: ClearJobSkipReasons :exec
UPDATE jobs
SET skip_reason = NULL,
    settings_set_id = sqlc.arg('settings_set_id')::uuid
WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- These jobs keep their verdict; they were judged by the new set.
-- name: StampJobsSettingsSet :exec
UPDATE jobs
SET settings_set_id = sqlc.arg('settings_set_id')::uuid
WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- Of these external ids on one job site, the ones a stored job has (any status).
-- name: ListStoredExternalIDs :many
SELECT external_id
FROM jobs
WHERE source = sqlc.arg('source')::text
  AND external_id = ANY(sqlc.arg('external_ids')::text[]);
