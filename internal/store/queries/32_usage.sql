-- v1-24 usage figures (F15): counters that carry no account, and the aggregates behind the three admin usage tabs.
-- Every query returns counts only: no email, id or per-account row leaves the database. Every account-based query
-- leaves out the excluded accounts (admins and test accounts, lower-cased emails passed as @excluded), at query time, so
-- adding an address to the list also changes past days. UTC days throughout.

-- name: IncrementCounters :exec
-- One upsert adds one to each metric of the day. The counted account (null for none) is looked up in the same
-- statement: an excluded account writes nothing, and no account is stored. The metrics array holds no duplicate.
INSERT INTO metrics_daily (date, metric, value)
SELECT (now() AT TIME ZONE 'UTC')::date, m, 1
FROM unnest(@metrics::text[]) AS m
WHERE sqlc.narg('user_id')::uuid IS NULL
   OR NOT EXISTS (
       SELECT 1 FROM users WHERE id = sqlc.narg('user_id')::uuid AND lower(email) = ANY(@excluded::text[])
   )
ON CONFLICT (date, metric) DO UPDATE SET value = metrics_daily.value + 1;

-- name: IncrementCountersBatch :exec
-- IncrementCounters for many requests at once (v1-76): the buffered counts of one process, each as (account or null,
-- metric, count, UTC day of the request). An excluded account is left out in this same statement, by the list given
-- now, exactly as IncrementCounters leaves it out; no account is stored, and one row per day and metric is added.
INSERT INTO metrics_daily (date, metric, value)
SELECT d.day, m.metric, sum(c.n)
FROM unnest(@users::uuid[]) WITH ORDINALITY AS u(user_id, i)
JOIN unnest(@metrics::text[]) WITH ORDINALITY AS m(metric, i) USING (i)
JOIN unnest(@counts::int[]) WITH ORDINALITY AS c(n, i) USING (i)
JOIN unnest(@days::date[]) WITH ORDINALITY AS d(day, i) USING (i)
WHERE u.user_id IS NULL
   OR NOT EXISTS (SELECT 1 FROM users WHERE id = u.user_id AND lower(email) = ANY(@excluded::text[]))
GROUP BY d.day, m.metric
ON CONFLICT (date, metric) DO UPDATE SET value = metrics_daily.value + EXCLUDED.value;

-- name: UsageDailyCounts :many
-- Per UTC day and kind, the number of rows of every account-based daily figure from since (its day is from_day).
-- kinds: ai_runs, vote_ai, vote_algo, vote_same, reviews, job_reports, signups, jobs_closed, dau (any channel),
-- dau_web, dau_mcp.
WITH ex AS (
    SELECT id FROM users WHERE lower(email) = ANY(@excluded::text[])
)
SELECT day, kind, count(*)::bigint AS n
FROM (
    SELECT (created_at AT TIME ZONE 'UTC')::date AS day, 'ai_runs'::text AS kind
    FROM ai_rankings WHERE created_at >= @since::timestamptz AND user_id NOT IN (SELECT id FROM ex)
    UNION ALL
    SELECT (created_at AT TIME ZONE 'UTC')::date, 'vote_' || vote
    FROM ai_rankings WHERE vote IS NOT NULL AND created_at >= @since::timestamptz AND user_id NOT IN (SELECT id FROM ex)
    UNION ALL
    SELECT (created_at AT TIME ZONE 'UTC')::date, 'reviews'
    FROM service_reviews WHERE created_at >= @since::timestamptz AND user_id NOT IN (SELECT id FROM ex)
    UNION ALL
    SELECT (created_at AT TIME ZONE 'UTC')::date, 'job_reports'
    FROM job_reports WHERE created_at >= @since::timestamptz AND user_id NOT IN (SELECT id FROM ex)
    UNION ALL
    SELECT (created_at AT TIME ZONE 'UTC')::date, 'signups'
    FROM users WHERE status <> 'deleted' AND created_at >= @since::timestamptz AND id NOT IN (SELECT id FROM ex)
    UNION ALL
    SELECT (closed_at AT TIME ZONE 'UTC')::date, 'jobs_closed'
    FROM jobs WHERE status = 'closed' AND skip_reason IS NULL AND closed_at >= @since::timestamptz
    UNION ALL
    SELECT day, 'dau'
    FROM user_active_days WHERE day >= @from_day::date AND user_id NOT IN (SELECT id FROM ex)
    UNION ALL
    SELECT day, 'dau_' || channel
    FROM user_channel_days WHERE day >= @from_day::date AND user_id NOT IN (SELECT id FROM ex)
) AS t
GROUP BY day, kind;

-- name: UsageJobsOpenByDay :many
-- Jobs open on each day of the range: first seen on or before the day, and not closed, or closed after it. A job a
-- setting skipped is not counted, as everywhere else.
SELECT d.day::date AS day, count(j.id)::bigint AS open_jobs
FROM generate_series(@from_day::date, @to_day::date, interval '1 day') AS d (day)
LEFT JOIN jobs j
    ON j.skip_reason IS NULL
   AND (j.first_seen_at AT TIME ZONE 'UTC')::date <= d.day::date
   AND (j.closed_at IS NULL OR (j.closed_at AT TIME ZONE 'UTC')::date > d.day::date)
GROUP BY d.day
ORDER BY d.day;

-- name: UsageCounters :many
-- The daily counters of the range: the exact keys and every key that starts with one of the prefixes.
SELECT date, metric, value::float8 AS value
FROM metrics_daily
WHERE date BETWEEN @from_day::date AND @to_day::date
  AND (
      metric = ANY(@keys::text[])
      OR EXISTS (SELECT 1 FROM unnest(@prefixes::text[]) AS p WHERE starts_with(metric, p))
  );

-- name: UsageCounterStarts :many
-- The first day each family of counters (a key or a prefix) ever has a row; a family with none is not returned, and
-- its days are "no data", not zero.
SELECT f::text AS family, min(m.date)::date AS first_day
FROM unnest(@families::text[]) AS f
JOIN metrics_daily m ON starts_with(m.metric, f)
GROUP BY f;

-- name: UsageChannelStart :one
-- The first day the channel split has rows; null before the first one (days before it are "any channel" only).
SELECT min(day)::date AS first_day FROM user_channel_days;

-- name: UsageFunnel :many
-- The funnel by sign-up week (Monday, UTC) for the weeks that start on or after from_day: people who signed up, and
-- how many of them reached each milestone.
SELECT date_trunc('week', created_at AT TIME ZONE 'UTC')::date AS week_start,
       count(*)::bigint AS signed_up,
       count(onboarded_at)::bigint AS onboarded,
       count(first_saved_at)::bigint AS first_saved,
       count(first_applied_at)::bigint AS first_applied,
       count(first_mcp_at)::bigint AS first_mcp
FROM users
WHERE status <> 'deleted'
  AND NOT (lower(email) = ANY(@excluded::text[]))
  AND date_trunc('week', created_at AT TIME ZONE 'UTC')::date >= @from_day::date
GROUP BY 1
ORDER BY 1;

-- name: UsageRetention :many
-- For each sign-up week and each of weeks 1, 2, 4 and 8, how many of the cohort were active on a day in
-- [7n, 7n+6] after their own sign-up day, on any channel ('any', user_active_days) and on each channel. A pair with
-- nobody active has no row.
SELECT c.week_start, w.n::int AS week, x.channel, count(DISTINCT c.id)::bigint AS retained
FROM (
    SELECT id, (created_at AT TIME ZONE 'UTC')::date AS signup,
           date_trunc('week', created_at AT TIME ZONE 'UTC')::date AS week_start
    FROM users
    WHERE status <> 'deleted' AND NOT (lower(email) = ANY(@excluded::text[]))
) AS c
CROSS JOIN unnest(ARRAY[1, 2, 4, 8]) AS w (n)
JOIN (
    SELECT user_id, day, 'any'::text AS channel FROM user_active_days
    UNION ALL
    SELECT user_id, day, channel FROM user_channel_days
) AS x ON x.user_id = c.id AND x.day BETWEEN c.signup + 7 * w.n AND c.signup + 7 * w.n + 6
WHERE c.week_start >= @from_day::date
GROUP BY c.week_start, w.n, x.channel;

-- name: UsageSourceValue :many
-- Per source: jobs open now, and the people holding one of its jobs as saved (saved or any later status) or as applied
-- (applied, interview, offer).
WITH open_jobs AS (
    SELECT source, count(*) AS n FROM jobs WHERE status = 'open' AND skip_reason IS NULL GROUP BY source
), held AS (
    SELECT j.source,
           count(DISTINCT uj.user_id) FILTER (WHERE uj.status IN ('saved', 'applied', 'interview', 'offer')) AS saved,
           count(DISTINCT uj.user_id) FILTER (WHERE uj.status IN ('applied', 'interview', 'offer')) AS applied
    FROM user_jobs uj
    JOIN jobs j ON j.id = uj.job_id
    JOIN users u ON u.id = uj.user_id
    WHERE NOT (lower(u.email) = ANY(@excluded::text[]))
    GROUP BY j.source
)
SELECT s.source::text AS source,
       COALESCE(open_jobs.n, 0)::bigint AS open_jobs,
       COALESCE(held.saved, 0)::bigint AS saved,
       COALESCE(held.applied, 0)::bigint AS applied
FROM (SELECT source FROM open_jobs UNION SELECT source FROM held) AS s
LEFT JOIN open_jobs ON open_jobs.source = s.source
LEFT JOIN held ON held.source = s.source
ORDER BY s.source;

-- name: SetDailyMetric :exec
-- A daily snapshot (v1-47): sets the day's value of a metric, replacing an earlier one, so a re-run is idempotent. It
-- differs from IncrementDailyMetric, which adds one.
INSERT INTO metrics_daily (date, metric, value)
VALUES (sqlc.arg(day)::date, sqlc.arg(metric)::text, sqlc.arg(value)::float8)
ON CONFLICT (date, metric) DO UPDATE SET value = EXCLUDED.value;

-- name: UsageFunnelTotals :one
-- Distinct people who signed up on or after from_day (UTC) and reached each milestone: UsageFunnel's steps over the
-- whole range instead of per sign-up week.
SELECT count(*)::bigint AS signed_up,
       count(onboarded_at)::bigint AS onboarded,
       count(first_saved_at)::bigint AS first_saved,
       count(first_applied_at)::bigint AS first_applied,
       count(first_mcp_at)::bigint AS first_mcp
FROM users
WHERE status <> 'deleted'
  AND NOT (lower(email) = ANY(@excluded::text[]))
  AND (created_at AT TIME ZONE 'UTC')::date >= @from_day::date;

-- name: UsageChannelPeople :many
-- Per channel (web, mcp), the distinct people active on a day from from_day to to_day. A channel with nobody has no
-- row.
WITH ex AS (
    SELECT id FROM users WHERE lower(email) = ANY(@excluded::text[])
)
SELECT channel::text AS channel, count(DISTINCT user_id)::bigint AS people
FROM user_channel_days
WHERE day BETWEEN @from_day::date AND @to_day::date AND user_id NOT IN (SELECT id FROM ex)
GROUP BY channel;

-- name: UsageReviewsAverage :one
-- The mean stars and the count of the service reviews written since the given time (average is 0 when there are none).
WITH ex AS (
    SELECT id FROM users WHERE lower(email) = ANY(@excluded::text[])
)
SELECT COALESCE(avg(stars), 0)::float8 AS average, count(*)::bigint AS reviews
FROM service_reviews
WHERE created_at >= @since::timestamptz AND user_id NOT IN (SELECT id FROM ex);

-- name: UsageWaitlist :one
-- The accounts waiting for a place, without the excluded accounts (admins and test accounts, as every usage figure).
SELECT count(*)::bigint AS waitlisted
FROM users
WHERE status = 'waitlist' AND NOT (lower(email) = ANY(@excluded::text[]));

-- name: AiSpendMonthToDay :one
-- v1-55: the AI spend of @day's UTC month from its first instant up to the end of @day (the next midnight is out). It
-- is the daily spend snapshot's AI figure and uses no clock. Whatever the role of the user who spent it.
SELECT COALESCE(sum(cost_usd), 0)::float8 AS spent_usd
FROM ai_usage
WHERE created_at >= date_trunc('month', sqlc.arg(day)::date::timestamp) AT TIME ZONE 'UTC'
  AND created_at < (sqlc.arg(day)::date + 1)::timestamp AT TIME ZONE 'UTC';

-- name: SpendHistory :many
-- v1-55: one row per UTC month, newest first, for the newest @months months that have any spend:% snapshot. Each source
-- keeps its own last day of the month (so the AWS figure, which stops a day early, and the AI one can differ); a
-- source with no row that month is NULL, never 0.
WITH last_day AS (
    SELECT DISTINCT ON (date_trunc('month', date::timestamp), metric)
           date_trunc('month', date::timestamp)::date AS month, metric, date, value
    FROM metrics_daily
    WHERE metric IN ('spend:aws_mtd_usd', 'spend:ai_mtd_usd')
    ORDER BY date_trunc('month', date::timestamp), metric, date DESC
), months AS (
    SELECT DISTINCT month FROM last_day ORDER BY month DESC LIMIT sqlc.arg(months)::int
)
SELECT m.month::date AS month,
       aws.date AS aws_day, aws.value AS aws_usd,
       ai.date AS ai_day, ai.value AS ai_usd
FROM months m
LEFT JOIN last_day aws ON aws.month = m.month AND aws.metric = 'spend:aws_mtd_usd'
LEFT JOIN last_day ai ON ai.month = m.month AND ai.metric = 'spend:ai_mtd_usd'
ORDER BY m.month DESC;
