-- M23 -- canonical seniority and salary period (v0-37). profiles.cv_json -> seniority and
-- profiles.prefs_json -> min_salary -> period are rewritten to the form's canonical values: trimmed, lowercase, single
-- spaces; seniority "lead / staff" (either order, any spacing) is "staff"; period synonyms (English, Spanish and
-- Portuguese, as in internal/profile/salary_periods.json; a test keeps the two equal) become month, year or hour.
-- Same rules as profile.CanonicalSeniority and profile.CanonicalPeriod. Any other value is only trimmed and lowercased.
-- Rewrites data only: no column or constraint changes, so it is expand-safe, and running it twice changes nothing.
--
-- Down: a no-op. The original spellings are not recorded and cannot be recovered; the server maps every write to
-- the canonical form, so the old spellings would not survive the next save anyway.

-- +goose Up
UPDATE profiles
SET cv_json = jsonb_set(cv_json, '{seniority}', to_jsonb(
    CASE WHEN canon IN ('lead/staff', 'staff/lead') THEN 'staff' ELSE canon END))
FROM (SELECT user_id AS uid,
             regexp_replace(lower(regexp_replace(btrim(cv_json ->> 'seniority'), '\s+', ' ', 'g')), '\s*/\s*', '/', 'g')
                 AS canon
      FROM profiles
      WHERE jsonb_typeof(cv_json -> 'seniority') = 'string') c
WHERE profiles.user_id = c.uid;

UPDATE profiles
SET prefs_json = jsonb_set(prefs_json, '{min_salary,period}', to_jsonb(
    CASE WHEN canon IN ('monthly', 'per month', 'a month', 'mensual', 'mensualmente', 'por mes', 'al mes', 'mes',
                        'mensal', 'por mês', 'ao mês', 'mês') THEN 'month'
         WHEN canon IN ('yearly', 'annual', 'annually', 'per year', 'a year', 'per annum', 'anual', 'anualmente',
                        'por año', 'al año', 'año', 'por ano', 'ao ano', 'ano') THEN 'year'
         WHEN canon IN ('hourly', 'per hour', 'an hour', 'por hora', 'a hora', 'hora') THEN 'hour'
         ELSE canon END))
FROM (SELECT user_id AS uid, lower(regexp_replace(btrim(prefs_json -> 'min_salary' ->> 'period'), '\s+', ' ', 'g'))
                 AS canon
      FROM profiles
      WHERE jsonb_typeof(prefs_json -> 'min_salary' -> 'period') = 'string') c
WHERE profiles.user_id = c.uid;

-- +goose Down
SELECT 1;
