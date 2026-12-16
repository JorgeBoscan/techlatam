-- v0-21 admin overview. Every query is an aggregate: no email, job text or review text leaves the database.
-- The month and the day boundaries are UTC.

-- name: TouchWebActivity :exec
-- At most one write an hour per user, so a busy session costs one cheap conditional UPDATE. The day rows (UTC) are
-- written only when that UPDATE ran, and a second touch the same day conflicts, so a user gets one row a day, and one
-- per channel (v1-24: the web channel beside the any-channel day).
WITH t AS (
    UPDATE users
    SET last_web_active_at = now()
    WHERE id = $1
      AND (last_web_active_at IS NULL OR last_web_active_at < now() - interval '1 hour')
    RETURNING id
), c AS (
    INSERT INTO user_channel_days (user_id, day, channel)
    SELECT id, (now() AT TIME ZONE 'UTC')::date, 'web' FROM t
    ON CONFLICT DO NOTHING
)
INSERT INTO user_active_days (user_id, day)
SELECT id, (now() AT TIME ZONE 'UTC')::date FROM t
ON CONFLICT DO NOTHING;

-- name: IncrementDailyMetric :exec
INSERT INTO metrics_daily (date, metric, value)
VALUES ((now() AT TIME ZONE 'UTC')::date, $1, 1)
ON CONFLICT (date, metric) DO UPDATE SET value = metrics_daily.value + 1;

-- name: AdminJobCounts :one
-- A job a setting skipped is not counted, as everywhere else.
SELECT
    count(*) FILTER (WHERE status = 'open') AS open_jobs,
    count(*) FILTER (
        WHERE status = 'closed' AND (closed_at AT TIME ZONE 'UTC')::date = (now() AT TIME ZONE 'UTC')::date
    ) AS closed_today
FROM jobs
WHERE skip_reason IS NULL;

-- name: AdminUserCounts :one
SELECT
    count(*) FILTER (WHERE status = 'active') AS active_users,
    count(*) FILTER (WHERE status = 'waitlist') AS waitlist_users
FROM users;

-- name: AdminWeeklyActive :one
-- MCP: a revoked token still counts, the person used the service that week. total counts a person once, whatever
-- channel they used.
WITH web AS (
    SELECT id AS user_id FROM users WHERE last_web_active_at >= now() - interval '7 days'
), mcp AS (
    SELECT DISTINCT user_id FROM api_tokens WHERE last_used_at >= now() - interval '7 days'
)
SELECT
    (SELECT count(*) FROM web) AS web_users,
    (SELECT count(*) FROM mcp) AS mcp_users,
    (SELECT count(*) FROM (SELECT user_id FROM web UNION SELECT user_id FROM mcp) AS either) AS total_users;

-- name: AiSpendThisMonth :one
-- The one sum the monthly AI budget guard and the overview share. Whatever the role of the user who spent it.
SELECT COALESCE(sum(cost_usd), 0)::float8 AS spent_usd
FROM ai_usage
WHERE created_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: AdminDailySeries :many
-- Thirty UTC days ending today, oldest first, always thirty rows: a day with nothing is a row of zeros.
WITH days AS (
    SELECT ((now() AT TIME ZONE 'UTC')::date - n)::date AS day FROM generate_series(0, 29) AS n
), since AS (
    SELECT (((now() AT TIME ZONE 'UTC')::date - 29)::timestamp AT TIME ZONE 'UTC') AS t
), ai AS (
    SELECT (created_at AT TIME ZONE 'UTC')::date AS day, sum(cost_usd) AS usd, count(*) AS runs
    FROM ai_usage WHERE created_at >= (SELECT t FROM since) GROUP BY 1
), tl AS (
    SELECT (created_at AT TIME ZONE 'UTC')::date AS day, count(*) AS n
    FROM tailorings WHERE created_at >= (SELECT t FROM since) GROUP BY 1
), mcp AS (
    SELECT date AS day, value FROM metrics_daily
    WHERE metric = 'mcp_calls' AND date >= (now() AT TIME ZONE 'UTC')::date - 29
)
SELECT
    days.day::date AS day,
    COALESCE(ai.usd, 0)::float8 AS ai_usd,
    COALESCE(ai.runs, 0)::bigint AS ai_runs,
    COALESCE(tl.n, 0)::bigint AS tailorings,
    COALESCE(mcp.value, 0)::bigint AS mcp_calls
FROM days
LEFT JOIN ai ON ai.day = days.day
LEFT JOIN tl ON tl.day = days.day
LEFT JOIN mcp ON mcp.day = days.day
ORDER BY days.day;

-- name: AdminServiceRating :one
SELECT COALESCE(avg(stars), 0)::float8 AS average, count(*) AS reviews FROM service_reviews;

-- name: AdminJobReports :one
-- Open means not resolved: job_reports.status is free text and nothing writes it yet, resolved_at is the marker.
SELECT count(*) AS open_reports, min(created_at)::timestamptz AS oldest
FROM job_reports
WHERE resolved_at IS NULL;

-- name: AdminParseUnknown :one
-- Share of unknown values among the three required features that can be unknown (work mode, seniority, salary)
-- over every open job that has been parsed. A salary is unknown when neither bound is known.
SELECT
    count(*) AS parsed_jobs,
    (
        count(*) FILTER (WHERE f.features_json -> 'work_mode' ->> 'value' = 'unknown')
        + count(*) FILTER (WHERE f.features_json -> 'seniority' ->> 'value' = 'unknown')
        + count(*) FILTER (
            WHERE f.features_json -> 'salary' ->> 'min' IS NULL AND f.features_json -> 'salary' ->> 'max' IS NULL
        )
    )::bigint AS unknown_fields
FROM jobs j
JOIN job_features f ON f.job_id = j.id
WHERE j.status = 'open' AND j.skip_reason IS NULL AND f.features_json IS NOT NULL;

-- name: AdminReviewQueue :one
-- Locations the parser could not resolve, until promoted by hand into the data files. unknown_terms also holds other
-- kinds (skill terms, titles), which are not the "Unresolved locations" figure, so only kind = 'location' counts.
SELECT count(*) AS queued FROM unknown_terms WHERE kind = 'location';

-- name: AdminSourceRuns :many
-- source_runs holds one row per source: its last run. open_jobs is what that source has open now, counted as
-- AdminJobCounts does (open, not skipped); a source with none shows 0. finished_at is null while the source's part of
-- a run is unfinished; started_at is then when it began.
SELECT
    r.source,
    r.outcome,
    r.started_at,
    r.finished_at,
    r.last_skipped_at,
    (
        SELECT count(*) FROM jobs j WHERE j.source = r.source AND j.status = 'open' AND j.skip_reason IS NULL
    ) AS open_jobs
FROM source_runs r
ORDER BY r.source;

-- name: ListUnknownTermsWithSamples :many
-- The admin unknown-terms tool (v1-02): the top terms, each with up to 3 open jobs whose location text (kind
-- location) or summary (kind skill) contains the term as a whole word, ignoring case, most recently posted first (an
-- undated job counts as newest). Whole word (v1-04): "li" is not in "client". The boundary is a character that is not
-- a letter, digit or underscore, not \m or \M, so "c++", "c#" and ".net" still match; the term is escaped for the
-- regular expression, and strpos on the lower-cased term is a cheap filter before the regex runs. Case: a location
-- term is stored as written ("San Francisco") while the text is lower-cased, so the term is lower-cased too.
-- Bounded on purpose: the CTE applies the term limit BEFORE the lateral join; the open jobs' text is lower-cased once
-- (docs), not once per term, which is the cost that matters; the lateral has LIMIT 3; the original text and the source
-- object are read after the limit, for the 3 chosen jobs only (so is the position of the match, which would otherwise
-- cost one regular expression per matching job); and the caller runs it read-only under a 5 s statement
-- timeout. One row per (term, sample); a term with no match has one row with a NULL job_id and source and an empty
-- context. The context is a raw 160-character window around the match: the caller cleans it, because job text is
-- third-party text.
WITH t AS (
    SELECT u.term, u.kind, u.count, u.last_seen_at, lower(u.term) AS lt,
           '(^|[^[:alnum:]_])(' || regexp_replace(lower(u.term), '([.^$*+?()\[\]{}|\\])', '\\\1', 'g')
               || ')($|[^[:alnum:]_])' AS pat
    FROM unknown_terms AS u
    WHERE sqlc.narg('kind')::text IS NULL OR u.kind = sqlc.narg('kind')::text
    ORDER BY u.count DESC, u.last_seen_at DESC, u.term
    LIMIT sqlc.arg('lim')::int
), docs AS MATERIALIZED (
    SELECT j.id, j.posted_at, lower(coalesce(j.location_text, '')) AS loc, lower(coalesce(j.summary, '')) AS txt
    FROM jobs AS j
    WHERE j.status = 'open'
      AND j.missed_runs = 0
      AND j.skip_reason IS NULL
)
SELECT t.term, t.kind, t.count, t.last_seen_at,
       s.job_id, f.sources_json AS source,
       coalesce(
           substr(
               CASE t.kind WHEN 'location' THEN j.location_text ELSE j.summary END,
               greatest(
                   regexp_instr(
                       lower(CASE t.kind WHEN 'location' THEN j.location_text ELSE j.summary END), t.pat, 1, 1, 0, '', 2
                   ) - 80,
                   1
               ),
               160
           ),
           ''
       )::text AS context
FROM t
LEFT JOIN LATERAL (
    SELECT d.id AS job_id, d.posted_at
    FROM docs AS d
    CROSS JOIN LATERAL (SELECT CASE t.kind WHEN 'location' THEN d.loc ELSE d.txt END AS doc) AS p
    WHERE strpos(p.doc, t.lt) > 0 AND p.doc ~ t.pat
    ORDER BY d.posted_at DESC, d.id
    LIMIT 3
) AS s ON true
LEFT JOIN jobs AS j ON j.id = s.job_id
LEFT JOIN job_features AS f ON f.job_id = s.job_id
ORDER BY t.count DESC, t.last_seen_at DESC, t.term, s.posted_at DESC, s.job_id;
