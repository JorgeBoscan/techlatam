-- M10 -- stored settings sets and their audit rows (mission v0-09).

-- Exactly one set is active (partial unique index settings_sets_one_active).
-- name: GetActiveSettingsSet :one
SELECT *
FROM settings_sets
WHERE active;

-- The active set with this content hash: "the same content is already live".
-- name: GetSettingsSetByHash :one
SELECT *
FROM settings_sets
WHERE content_hash = $1 AND active;

-- name: InsertSettingsSet :one
INSERT INTO settings_sets (id, origin, files, loaded_by, content_hash)
VALUES (gen_random_uuid(), $1, $2, $3, $4)
RETURNING id;

-- Run before ActivateSettingsSet: the unique index allows one active row.
-- name: DeactivateSettingsSets :exec
UPDATE settings_sets SET active = false WHERE active;

-- name: ActivateSettingsSet :exec
UPDATE settings_sets SET active = true WHERE id = $1;

-- Serialises activations. 7210009 is this lock's key: any constant not used
-- by another advisory lock in this database. Held until the transaction ends.
-- name: LockSettingsActivation :exec
SELECT pg_advisory_xact_lock(7210009);

-- One audit row for a settings load or refresh. A CLI run has an actor and
-- no user id; an HTTP run has the admin's user id.
-- name: InsertSettingsAudit :one
INSERT INTO admin_audit (id, admin_user_id, actor, action, target_type, target_id, reason, details_json)
VALUES (gen_random_uuid(), sqlc.narg('admin_user_id'), sqlc.arg('actor'), sqlc.arg('action'), 'settings_set',
        sqlc.arg('target_id'), sqlc.arg('reason'), sqlc.arg('details_json'))
RETURNING id;

-- name: SettingsRefreshAgeMs :one
-- Milliseconds since the newest settings refresh attempt by anyone (website or CLI), on the database clock, for
-- the route's global cooldown; no row when none.
SELECT (extract(epoch FROM now() - created_at) * 1000)::bigint AS age_ms
FROM admin_audit WHERE action = 'settings.refresh' ORDER BY created_at DESC LIMIT 1;
