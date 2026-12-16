-- Daily public-site totals (v1-24): the site-log summary replaces one day's site:* rows in metrics_daily. The keys are
-- counts of page groups, countries and referring hosts; nothing identifies a visitor. No table and no migration.

-- name: DeleteSiteMetricsForDay :exec
DELETE FROM metrics_daily WHERE date = sqlc.arg(day)::date AND metric LIKE 'site:%';

-- name: InsertSiteMetrics :exec
INSERT INTO metrics_daily (date, metric, value)
SELECT sqlc.arg(day)::date, unnest(sqlc.arg(metrics)::text[]), unnest(sqlc.arg(values)::bigint[]);

-- name: SiteMetricsExistForDay :one
SELECT EXISTS (SELECT 1 FROM metrics_daily WHERE date = sqlc.arg(day)::date AND metric LIKE 'site:%');
