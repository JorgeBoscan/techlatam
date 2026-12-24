-- CV statistics (F15): the consent of the person and the counts behind the admin figures. Nothing is stored for this
-- purpose: a withdrawal is only the appended consent row.

-- name: LatestCVStatisticsConsent :one
SELECT granted, text_version, created_at FROM consents
WHERE user_id = sqlc.arg(user_id) AND purpose = 'cv_statistics'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: InsertCVStatisticsConsent :exec
INSERT INTO consents (id, user_id, purpose, granted, text_version)
VALUES (sqlc.arg(id), sqlc.arg(user_id), 'cv_statistics', sqlc.arg(granted), sqlc.arg(text_version));

-- name: CVStatisticsConsentingAt :one
-- The people whose latest cv_statistics consent row created before @at is a grant, leaving out the excluded accounts
-- (admins and test accounts, lower-cased emails passed as @excluded: a non-NULL array, [] when empty). With @at NULL
-- there is no upper bound: it is the current stock, and a withdrawal counts the moment it is written whatever the
-- clocks say. With a window's start it is the stock then (the consent history is append-only).
SELECT count(*)::bigint
FROM users u
JOIN LATERAL (
    SELECT c.granted FROM consents c
    WHERE c.user_id = u.id AND c.purpose = 'cv_statistics' AND c.created_at < COALESCE(sqlc.narg('at')::timestamptz, 'infinity'::timestamptz)
    ORDER BY c.created_at DESC, c.id DESC
    LIMIT 1
) latest ON latest.granted
WHERE NOT (lower(u.email) = ANY(@excluded::text[]));

-- name: CVStatisticsUsers :one
-- The signed-up accounts now, leaving out the excluded accounts (as every usage figure).
SELECT count(*)::bigint FROM users u WHERE NOT (lower(u.email) = ANY(@excluded::text[]));

-- name: CVStatisticsApplications :many
-- One row per (group, consenting person) over the applications whose applied_at falls in [@from, @to), whatever their
-- status is now: how many of that person's applications are in the group, and how many of them are interview or offer
-- now (interviewed) and offer now (offered). The person is a number ordered over the consenting people, never an id.
-- dimension is all (key 'all'), tailored (key tailored or not_tailored, per application: a tailorings row for the same
-- user and job), skill, or role (key 'family|level'). The profile's skills are grouped by lower(btrim(name)). A role is
-- one of the person's role families by their one seniority, both lower(btrim(value)) and counted only when in @families
-- and @levels (lower-cased keys and levels of the active settings set, [] when empty: no row), so free text never
-- becomes a group (v1-46). An application counts once in a group however many times the profile lists the value.
-- added_jobs is never read. The small-group cut and every other privacy rule are the caller's.
WITH consenting AS (
    SELECT u.id, (dense_rank() OVER (ORDER BY u.id))::int AS ord
    FROM users u
    JOIN LATERAL (
        SELECT c.granted FROM consents c
        WHERE c.user_id = u.id AND c.purpose = 'cv_statistics'
        ORDER BY c.created_at DESC, c.id DESC
        LIMIT 1
    ) latest ON latest.granted
    WHERE NOT (lower(u.email) = ANY(@excluded::text[]))
), apps AS (
    SELECT c.ord, c.id AS user_id, uj.job_id,
           (uj.status IN ('interview', 'offer')) AS interviewed,
           (uj.status = 'offer') AS offered,
           EXISTS (SELECT 1 FROM tailorings t WHERE t.user_id = uj.user_id AND t.job_id = uj.job_id) AS tailored
    FROM consenting c
    JOIN user_jobs uj ON uj.user_id = c.id
    WHERE uj.applied_at >= @from_at::timestamptz AND uj.applied_at < @to_at::timestamptz
), members AS (
    SELECT a.ord, a.job_id, 'all'::text AS dimension, 'all'::text AS key, a.interviewed, a.offered
    FROM apps a
    UNION
    SELECT a.ord, a.job_id, 'tailored', CASE WHEN a.tailored THEN 'tailored' ELSE 'not_tailored' END,
           a.interviewed, a.offered
    FROM apps a
    UNION
    SELECT a.ord, a.job_id, 'skill', left(lower(btrim(s.value ->> 'name')), 100), a.interviewed, a.offered
    FROM apps a
    JOIN profiles p ON p.user_id = a.user_id
    CROSS JOIN LATERAL jsonb_array_elements(
        CASE WHEN jsonb_typeof(p.cv_json -> 'skills') = 'array' THEN p.cv_json -> 'skills' ELSE '[]'::jsonb END
    ) AS s(value)
    UNION
    SELECT a.ord, a.job_id, 'role', lower(btrim(r.value)) || '|' || lower(btrim(p.cv_json ->> 'seniority')),
           a.interviewed, a.offered
    FROM apps a
    JOIN profiles p ON p.user_id = a.user_id
    CROSS JOIN LATERAL jsonb_array_elements_text(
        CASE WHEN jsonb_typeof(p.cv_json -> 'role_families') = 'array' THEN p.cv_json -> 'role_families' ELSE '[]'::jsonb END
    ) AS r(value)
    WHERE lower(btrim(r.value)) = ANY(@families::text[])
      AND lower(btrim(p.cv_json ->> 'seniority')) = ANY(@levels::text[])
)
SELECT dimension::text AS dimension, key::text AS key, ord::int AS person,
       count(*)::bigint AS applied,
       (count(*) FILTER (WHERE interviewed))::bigint AS interviewed,
       (count(*) FILTER (WHERE offered))::bigint AS offered
FROM members
WHERE key <> ''
GROUP BY dimension, key, ord
ORDER BY dimension, key, ord;
