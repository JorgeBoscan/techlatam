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

-- name: CVStatisticsConsentingUsers :one
-- The people whose latest cv_statistics consent row is a grant, leaving out the excluded accounts (admins and test
-- accounts, lower-cased emails passed as @excluded: a non-NULL array, [] when empty).
SELECT count(*)::bigint
FROM users u
JOIN LATERAL (
    SELECT c.granted FROM consents c
    WHERE c.user_id = u.id AND c.purpose = 'cv_statistics'
    ORDER BY c.created_at DESC, c.id DESC
    LIMIT 1
) latest ON latest.granted
WHERE NOT (lower(u.email) = ANY(@excluded::text[]));

-- name: CVStatisticsGroups :many
-- Per group, the consenting applicants in it and how many of them interviewed or got an offer. An applicant has at least
-- one shared job at applied, interview or offer; a person counts once in every group they belong to. dimension is
-- applicant (key 'all'), skill, role_family, seniority or tailored (key tailored or not_tailored). The profile's skills
-- are grouped by lower(btrim(name)). Role families and seniority are grouped by lower(btrim(value)) and counted only
-- when that is in @families or @levels (lower-cased keys and levels of the active settings set, [] when empty: no
-- group), so free text never becomes a group (v1-46). added_jobs is never read. The small-group cut is the caller's.
WITH consenting AS (
    SELECT u.id
    FROM users u
    JOIN LATERAL (
        SELECT c.granted FROM consents c
        WHERE c.user_id = u.id AND c.purpose = 'cv_statistics'
        ORDER BY c.created_at DESC, c.id DESC
        LIMIT 1
    ) latest ON latest.granted
    WHERE NOT (lower(u.email) = ANY(@excluded::text[]))
), applicants AS (
    SELECT c.id AS user_id,
           bool_or(uj.status IN ('interview', 'offer')) AS interviewed,
           bool_or(uj.status = 'offer') AS offered,
           bool_or(EXISTS (SELECT 1 FROM tailorings t WHERE t.user_id = uj.user_id AND t.job_id = uj.job_id)) AS tailored
    FROM consenting c
    JOIN user_jobs uj ON uj.user_id = c.id AND uj.status IN ('applied', 'interview', 'offer')
    GROUP BY c.id
), members AS (
    SELECT a.user_id, 'applicant'::text AS dimension, 'all'::text AS key, a.interviewed, a.offered
    FROM applicants a
    UNION
    SELECT a.user_id, 'tailored', CASE WHEN a.tailored THEN 'tailored' ELSE 'not_tailored' END, a.interviewed, a.offered
    FROM applicants a
    UNION
    SELECT a.user_id, 'skill', left(lower(btrim(s.value ->> 'name')), 100), a.interviewed, a.offered
    FROM applicants a
    JOIN profiles p ON p.user_id = a.user_id
    CROSS JOIN LATERAL jsonb_array_elements(
        CASE WHEN jsonb_typeof(p.cv_json -> 'skills') = 'array' THEN p.cv_json -> 'skills' ELSE '[]'::jsonb END
    ) AS s(value)
    UNION
    SELECT a.user_id, 'role_family', lower(btrim(r.value)), a.interviewed, a.offered
    FROM applicants a
    JOIN profiles p ON p.user_id = a.user_id
    CROSS JOIN LATERAL jsonb_array_elements_text(
        CASE WHEN jsonb_typeof(p.cv_json -> 'role_families') = 'array' THEN p.cv_json -> 'role_families' ELSE '[]'::jsonb END
    ) AS r(value)
    WHERE lower(btrim(r.value)) = ANY(@families::text[])
    UNION
    SELECT a.user_id, 'seniority', lower(btrim(p.cv_json ->> 'seniority')), a.interviewed, a.offered
    FROM applicants a
    JOIN profiles p ON p.user_id = a.user_id
    WHERE lower(btrim(p.cv_json ->> 'seniority')) = ANY(@levels::text[])
)
SELECT dimension::text AS dimension, key::text AS key, count(*)::bigint AS people,
       (count(*) FILTER (WHERE interviewed))::bigint AS interviewed,
       (count(*) FILTER (WHERE offered))::bigint AS offered
FROM members
WHERE key <> ''
GROUP BY dimension, key
ORDER BY dimension, key;
