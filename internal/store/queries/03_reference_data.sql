-- M3 — curated reference data. Shape proved: a text[] column (countries).
-- Proves generation only, not a feature (C-002).

-- name: GetRegionByName :one
SELECT name, countries
FROM regions
WHERE name = $1;

-- DeleteRegions and InsertRegion replace the whole table inside one
-- transaction at the start of a run (FR-015): a region removed from the data
-- must disappear, which an insert-only or update-only write cannot do.
-- name: DeleteRegions :exec
DELETE FROM regions;

-- name: InsertRegion :exec
INSERT INTO regions (name, countries)
VALUES ($1, $2);
