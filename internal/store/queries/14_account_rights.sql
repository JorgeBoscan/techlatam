-- Mission v0-19: account rights (delete, export, settings).

-- DeleteUser removes the account. Every user-keyed table cascades; admin_audit is ON DELETE RESTRICT, so an
-- account with admin history fails with a foreign-key violation (the caller maps it to "admin cannot delete").
-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1;

-- InsertDeletedSubject remembers an opaque sign-in subject (no contact data) so an old token cannot re-create it.
-- name: InsertDeletedSubject :exec
INSERT INTO deleted_subjects (cognito_sub) VALUES ($1)
ON CONFLICT (cognito_sub) DO UPDATE SET deleted_at = now();

-- IsSubjectDeleted is true while the tombstone is younger than ttl_minutes (the ID-token lifetime).
-- name: IsSubjectDeleted :one
SELECT EXISTS (
    SELECT 1 FROM deleted_subjects
    WHERE cognito_sub = @cognito_sub AND deleted_at > now() - make_interval(mins => @ttl_minutes::int)
);

-- PurgeDeletedSubjects drops tombstones older than ttl_minutes.
-- name: PurgeDeletedSubjects :exec
DELETE FROM deleted_subjects WHERE deleted_at <= now() - make_interval(mins => @ttl_minutes::int);

-- UpdateUserSettings changes only the fields that are given.
-- name: UpdateUserSettings :one
UPDATE users
SET locale = COALESCE(sqlc.narg(locale), locale),
    theme = COALESCE(sqlc.narg(theme), theme)
WHERE id = @id
RETURNING id, cognito_sub, email, locale, theme, status, created_at, last_web_active_at,
       status_before_ban, banned_at, cognito_username,
       onboarded_at, first_saved_at, first_applied_at, first_mcp_at;
