-- The id of the active set alone: the auth source's cheap check, so the whole
-- set is read again only when this id changed.
-- name: GetActiveSettingsSetID :one
SELECT id
FROM settings_sets
WHERE active;
