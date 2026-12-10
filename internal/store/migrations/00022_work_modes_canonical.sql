-- M22 -- canonical work modes (v0-36). Every work_modes entry in profiles.prefs_json is lowercased and loses its
-- spaces, hyphens and underscores when that makes it remote, hybrid or onsite ("on_site", "On-site", "ON SITE" all
-- become "onsite"); any other value is only trimmed and lowercased, empty entries and repeats go, and the order stays.
-- Same rule as profile.CanonicalWorkMode. Rewrites data only: no column or constraint changes, so it is expand-safe.
--
-- Down: the original spellings are not recorded and cannot be recovered (the website wrote "on_site", an assistant
-- might have written anything), so it maps "onsite" to "on_site". Both read the same after this migration, because
-- the server maps every write to the canonical form.

-- +goose Up
UPDATE profiles p
SET prefs_json = jsonb_set(p.prefs_json, '{work_modes}', COALESCE((
    SELECT jsonb_agg(canon ORDER BY first_pos)
    FROM (
        SELECT canon, min(pos) AS first_pos
        FROM (
            SELECT CASE WHEN regexp_replace(lowered, '[ _-]', '', 'g') IN ('remote', 'hybrid', 'onsite')
                        THEN regexp_replace(lowered, '[ _-]', '', 'g') ELSE lowered END AS canon,
                   pos
            FROM (
                SELECT lower(btrim(v)) AS lowered, pos
                FROM jsonb_array_elements_text(p.prefs_json -> 'work_modes') WITH ORDINALITY AS t(v, pos)
            ) lowered_modes
        ) mapped
        WHERE canon <> ''
        GROUP BY canon
    ) deduped
), '[]'::jsonb))
WHERE jsonb_typeof(p.prefs_json -> 'work_modes') = 'array';

-- +goose Down
UPDATE profiles p
SET prefs_json = jsonb_set(p.prefs_json, '{work_modes}', (
    SELECT COALESCE(jsonb_agg(CASE WHEN v = 'onsite' THEN 'on_site' ELSE v END ORDER BY pos), '[]'::jsonb)
    FROM jsonb_array_elements_text(p.prefs_json -> 'work_modes') WITH ORDINALITY AS t(v, pos)
))
WHERE jsonb_typeof(p.prefs_json -> 'work_modes') = 'array';
