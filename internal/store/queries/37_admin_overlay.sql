-- The admin pending-changes overlay (v1-41). See migration 00036 and internal/settings/overlay.go.

-- name: UpsertCompanyOverride :exec
-- A repeated change to the same target replaces enabled; a name already stored is kept when the new one is NULL.
INSERT INTO company_overrides (source, board, name, enabled, updated_by)
VALUES (@source, @board, sqlc.narg('name'), @enabled, @updated_by)
ON CONFLICT (source, board) DO UPDATE
SET enabled = EXCLUDED.enabled,
    name = COALESCE(EXCLUDED.name, company_overrides.name),
    updated_by = EXCLUDED.updated_by,
    updated_at = now();

-- name: UpsertSourceOverride :exec
INSERT INTO source_overrides (source, enabled, updated_by)
VALUES (@source, @enabled, @updated_by)
ON CONFLICT (source) DO UPDATE
SET enabled = EXCLUDED.enabled,
    updated_by = EXCLUDED.updated_by,
    updated_at = now();

-- name: ListCompanyOverrides :many
SELECT source, board, name, enabled, updated_by, updated_at
FROM company_overrides
ORDER BY source, board;

-- name: ListSourceOverrides :many
SELECT source, enabled, updated_by, updated_at
FROM source_overrides
ORDER BY source;

-- name: DeleteCompanyOverride :exec
DELETE FROM company_overrides WHERE source = @source AND board = @board;

-- name: DeleteSourceOverride :exec
DELETE FROM source_overrides WHERE source = @source;
