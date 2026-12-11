-- Sign-up burst warning (v1-01): how many accounts were created today (UTC), for the admin overview.

-- name: CountSignupsToday :one
SELECT count(*)::int AS signups
FROM users
WHERE status <> 'deleted'
  AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';
