-- M3 — curated reference data. Shape proved: a text[] column (countries).
-- Proves generation only, not a feature (C-002).

-- name: GetRegionByName :one
SELECT name, countries
FROM regions
WHERE name = $1;
