-- The waitlist place (spec FR-016). Computed from users alone: no table, no
-- migration, nothing stored, so it is live by construction.

-- WaitlistPosition is the caller's 1-based place among the accounts that are
-- waitlisted right now, oldest sign-up first, ties broken by id. It reads a
-- count and nothing about the other accounts. The caller passes its own
-- created_at and id.
-- ponytail: a scan of the waitlisted rows; a partial index on users(created_at, id)
-- WHERE status = 'waitlist' is the upgrade if this is ever measured slow.
-- name: WaitlistPosition :one
SELECT (count(*) + 1)::int AS position
FROM users w
WHERE w.status = 'waitlist'
  AND (w.created_at, w.id) < (sqlc.arg('created_at')::timestamptz, sqlc.arg('id')::uuid);
