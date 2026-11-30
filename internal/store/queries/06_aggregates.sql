-- M6 — aggregates. Shape proved: a composite-key lookup on the public,
-- aggregates-only table. Proves generation only, not a feature (C-002).

-- name: GetCountryStats :one
SELECT date, country, stats_json
FROM country_stats
WHERE date = $1 AND country = $2;
