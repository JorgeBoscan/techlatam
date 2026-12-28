-- M2 — profile and consent. Shape proved: a jsonb column (cv_json,
-- prefs_json). Proves generation only, not a feature (C-002).

-- name: GetProfile :one
SELECT user_id, cv_json, prefs_json, schema_version, updated_at, source
FROM profiles
WHERE user_id = $1;

-- name: GetProfileFlags :one
-- What GET /v1/me needs of the profile without the whole document (v1-76): whether each column holds anything beyond
-- null or {}, how the row was last written, and the two columns cut down to the top-level keys the required set
-- (profile.RequiredPointers) reads, which is all profile.Complete looks at. A column that is not an object comes back
-- unchanged. Only profile.v1-valid documents are stored (the profile service validates every write, Service.schemaFields),
-- so the keys read here are never of another type.
SELECT
    p.user_id,
    p.cv_json NOT IN ('null'::jsonb, '{}'::jsonb) AS has_cv,
    p.prefs_json NOT IN ('null'::jsonb, '{}'::jsonb) AS has_prefs,
    CASE WHEN jsonb_typeof(p.cv_json) = 'object'
         THEN (SELECT COALESCE(jsonb_object_agg(e.key, e.value), '{}'::jsonb)
               FROM jsonb_each(p.cv_json) AS e WHERE e.key = ANY(@keys::text[]))
         ELSE p.cv_json END::jsonb AS cv_required,
    CASE WHEN jsonb_typeof(p.prefs_json) = 'object'
         THEN (SELECT COALESCE(jsonb_object_agg(e.key, e.value), '{}'::jsonb)
               FROM jsonb_each(p.prefs_json) AS e WHERE e.key = ANY(@keys::text[]))
         ELSE p.prefs_json END::jsonb AS prefs_required,
    p.source
FROM profiles p
WHERE p.user_id = @user_id;
