-- Manual source re-runs (v1-21): the cooldown is read from the audit trail, so no table and no migration. An accepted
-- re-run writes one admin_audit row (action 'source.rerun', target_type 'source', target_id the source key).

-- name: LastSourceReruns :many
SELECT target_id AS source, max(created_at)::timestamptz AS last_at
FROM admin_audit
WHERE action = 'source.rerun' AND target_type = 'source' AND target_id IS NOT NULL
GROUP BY target_id;

-- name: LastSourceRerun :one
-- No row is pgx.ErrNoRows: the source was never re-run by hand.
SELECT max(created_at)::timestamptz AS last_at
FROM admin_audit
WHERE action = 'source.rerun' AND target_type = 'source' AND target_id = sqlc.arg(source)::text
HAVING count(*) > 0;

-- name: LockSourceRerun :exec
-- Serialises two re-runs of one source: held until the transaction ends.
SELECT pg_advisory_xact_lock(hashtext('source.rerun:' || sqlc.arg(source)::text));
