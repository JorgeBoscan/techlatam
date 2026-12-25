-- v1-72 restore replay (docs: infra/RUNBOOK.md "Restore the database", step 9). `admin restore-replay --since T` reads the
-- backup branch (OLD, read-only: the state before the restore) and the restored branch (NEW), and with --apply writes to
-- NEW only. A query marked "reads" runs on either side and changes nothing. A query marked "copies" inserts a record from
-- OLD into NEW and is idempotent (ON CONFLICT or NOT EXISTS), so running it twice changes nothing. Re-applied changes
-- (delete, ban, reset, withdrawal, revoke, pause, grant) are not here: the command calls the product's own statements
-- (14_account_rights.sql, 23_user_ban.sql, 24_account_reset.sql, 25_ai_run.sql, 32_tailoring.sql, 28_abuse.sql,
-- 36_pause.sql, 15_oauth.sql). Nothing here names added_jobs (21_added_jobs.sql is the only file F18 lets name it).
-- The "after" and "before" bounds are parameters: the command passes T minus or plus a fixed margin, because created_at
-- is the start time of the writing transaction, so a row dated before T can commit after it.

-- reads: how many rows are dated at or before a time, and a digest of their ids (equal on both sides when the append-only
-- record is the same). Never an id.
-- name: ReplayAuditDigest :one
SELECT count(*)::bigint AS n, coalesce(md5(string_agg(id::text, ',' ORDER BY id)), '')::text AS digest
FROM admin_audit
WHERE created_at <= sqlc.arg('before')::timestamptz;

-- name: ReplayAIUsageDigest :one
SELECT count(*)::bigint AS n, coalesce(md5(string_agg(id::text, ',' ORDER BY id)), '')::text AS digest
FROM ai_usage
WHERE created_at <= sqlc.arg('before')::timestamptz;

-- reads: the newest audit row (NULL when there is none).
-- name: ReplayNewestAudit :one
SELECT max(created_at)::timestamptz AS newest FROM admin_audit;

-- reads: how many audit rows exist after a time.
-- name: ReplayAuditCountSince :one
SELECT count(*) FROM admin_audit WHERE created_at > sqlc.arg('after')::timestamptz;

-- reads: the target of every replay record written after a time (the marker of an applied replay).
-- name: ReplayMarkerTargets :many
SELECT coalesce(target_id, '')::text AS target
FROM admin_audit
WHERE action = 'database.restore_replay' AND created_at > sqlc.arg('after')::timestamptz;

-- reads: the ids of every row after a time in the four tables a restore rewinds and the replay copies. A row after T that
-- is on both sides means T is wrong.
-- name: ReplayIDsAfter :many
SELECT id FROM users WHERE created_at > sqlc.arg('after')::timestamptz
UNION ALL
SELECT id FROM consents WHERE created_at > sqlc.arg('after')::timestamptz
UNION ALL
SELECT id FROM ai_usage WHERE created_at > sqlc.arg('after')::timestamptz
UNION ALL
SELECT id FROM admin_audit WHERE created_at > sqlc.arg('after')::timestamptz;

-- reads: the ids of every account and consent row dated at or before a time. The backup only ever loses such rows after
-- T (a deletion, a reset), never gains them, so each must exist on the restored side or T is later than the restore point.
-- name: ReplayIDsUpTo :many
SELECT id FROM users WHERE created_at <= sqlc.arg('before')::timestamptz
UNION ALL
SELECT id FROM consents WHERE created_at <= sqlc.arg('before')::timestamptz;

-- reads: which of these ids exist in those four tables.
-- name: ReplayExistingIDs :many
SELECT id FROM users WHERE id = ANY(sqlc.arg('ids')::uuid[])
UNION ALL
SELECT id FROM consents WHERE id = ANY(sqlc.arg('ids')::uuid[])
UNION ALL
SELECT id FROM ai_usage WHERE id = ANY(sqlc.arg('ids')::uuid[])
UNION ALL
SELECT id FROM admin_audit WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- reads: every account's id, status and creation time (no email, no other column).
-- name: ReplayUserStates :many
SELECT id, status, created_at FROM users;

-- reads: accounts created after a time, with the columns FR-014 allows and no others, for the minimal account row.
-- name: ReplayUsersCreatedAfter :many
SELECT id, cognito_sub, email, status, status_before_ban, banned_at, cognito_username, created_at
FROM users
WHERE created_at > sqlc.arg('after')::timestamptz
ORDER BY created_at, id;

-- reads: banned accounts (id only). A ban is decided by state, never by its time: the restored side either has the account
-- banned or it does not.
-- name: ReplayBannedUserIDs :many
SELECT id FROM users WHERE status = 'banned';

-- reads: accounts whose status is paused (an account's own pause, 36_pause.sql).
-- name: ReplayPausedUserIDs :many
SELECT id FROM users WHERE status = 'paused';

-- reads: consent rows, audit rows, AI usage rows, receipts and tombstones after a time, whole (they are copied back).
-- name: ReplayConsentsAfter :many
SELECT * FROM consents WHERE created_at > sqlc.arg('after')::timestamptz ORDER BY created_at, id;

-- name: ReplayAIUsageAfter :many
SELECT * FROM ai_usage WHERE created_at > sqlc.arg('after')::timestamptz ORDER BY created_at, id;

-- name: ReplayAuditAfter :many
SELECT * FROM admin_audit WHERE created_at > sqlc.arg('after')::timestamptz ORDER BY created_at, id;

-- name: ReplayReceiptsAfter :many
SELECT * FROM consent_receipts WHERE kept_at > sqlc.arg('after')::timestamptz;

-- name: ReplayTombstonesAfter :many
SELECT * FROM deleted_subjects WHERE deleted_at > sqlc.arg('after')::timestamptz;

-- reads: which of these AI rankings exist (ai_usage.ai_ranking_id is cleared when it does not, as the schema's own
-- ON DELETE SET NULL rule does).
-- name: ReplayExistingRankingIDs :many
SELECT id FROM ai_rankings WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- reads: revoked tokens (id and the time), decided by state like the bans, and the state of given tokens.
-- name: ReplayRevoked :many
SELECT id, revoked_at FROM api_tokens WHERE revoked_at IS NOT NULL;

-- name: ReplayTokenStates :many
SELECT id, revoked_at FROM api_tokens WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- reads: the five columns a refresh rotation rewrites (15_oauth.sql RotateOAuthRefresh), for every OAuth connection.
-- name: ReplayOAuthHashes :many
SELECT id, hash, expires_at, previous_refresh_hash, refresh_hash, refresh_expires_at
FROM api_tokens
WHERE client_id IS NOT NULL;

-- reads: the switched-off sources and companies are read with ListSourceOverrides and ListCompanyOverrides
-- (37_admin_overlay.sql); the second factor rows are read whole, and the AI grants by user id.
-- name: ReplaySecondFactors :many
SELECT * FROM admin_second_factors;

-- name: ReplayAIGrantUserIDs :many
SELECT user_id FROM ai_grants;

-- copies: a consent record. The same id twice does nothing.
-- name: ReplayInsertConsent :exec
INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
VALUES (@id, @user_id, @purpose, @granted, @text_version, @created_at)
ON CONFLICT (id) DO NOTHING;

-- copies: an AI usage row (the spend ledger). The caller has already cleared a user or ranking NEW lacks.
-- name: ReplayInsertAIUsage :exec
INSERT INTO ai_usage (id, user_id, purpose, model, input_tokens, output_tokens, cost_usd, created_at, subject_key,
                      ai_ranking_id, succeeded)
VALUES (@id, @user_id, @purpose, @model, @input_tokens, @output_tokens, @cost_usd, @created_at, @subject_key,
        @ai_ranking_id, @succeeded)
ON CONFLICT (id) DO NOTHING;

-- copies: an audit row (append-only).
-- name: ReplayInsertAudit :exec
INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, details_json, created_at, actor)
VALUES (@id, @admin_user_id, @action, @target_type, @target_id, @reason, @details_json, @created_at, @actor)
ON CONFLICT (id) DO NOTHING;

-- copies: a consent receipt. The table has no primary key, so a row identical in every column is not inserted twice.
-- name: ReplayInsertReceipt :exec
INSERT INTO consent_receipts (subject_key, key_fingerprint, purpose, text_version, granted, consented_at, kept_at)
SELECT @subject_key::bytea, @key_fingerprint::text, @purpose::text, @text_version::text, @granted::boolean,
       @consented_at::timestamptz, @kept_at::timestamptz
WHERE NOT EXISTS (
    SELECT 1 FROM consent_receipts r
    WHERE r.subject_key = @subject_key::bytea AND r.key_fingerprint = @key_fingerprint::text
      AND r.purpose = @purpose::text AND r.text_version = @text_version::text AND r.granted = @granted::boolean
      AND r.consented_at = @consented_at::timestamptz AND r.kept_at = @kept_at::timestamptz
);

-- copies: a deletion tombstone; the later deleted_at wins.
-- name: ReplayUpsertTombstone :exec
INSERT INTO deleted_subjects (cognito_sub, deleted_at) VALUES (@cognito_sub, @deleted_at)
ON CONFLICT (cognito_sub) DO UPDATE SET deleted_at = GREATEST(deleted_subjects.deleted_at, EXCLUDED.deleted_at);

-- copies: the minimal account row of FR-014 (the listed columns only; everything else takes the table's defaults).
-- name: ReplayInsertUserRow :exec
INSERT INTO users (id, cognito_sub, email, status, status_before_ban, banned_at, cognito_username, created_at)
VALUES (@id, @cognito_sub, @email, @status, @status_before_ban, @banned_at, @cognito_username, @created_at)
ON CONFLICT (id) DO NOTHING;

-- copies: the five columns of a refresh rotation, by token id, for an OAuth connection only.
-- name: ReplaySetOAuthHashes :exec
UPDATE api_tokens
SET hash = @hash,
    expires_at = @expires_at,
    previous_refresh_hash = @previous_refresh_hash,
    refresh_hash = @refresh_hash,
    refresh_expires_at = @refresh_expires_at
WHERE id = @id AND client_id IS NOT NULL;

-- copies: an admin's second factor row as it is on OLD (a reset or a lockout after T). With the same secret the restored
-- side keeps whatever is further along (an admin signing in after the restore moved last_step on, a failed code raised
-- the count or the lock), so a restore-then-replay never rewinds the replay guard or shortens a lockout; with another
-- secret (a re-enrolment on OLD) the backup's row wins whole.
-- name: ReplayUpsertSecondFactor :exec
INSERT INTO admin_second_factors (user_id, secret_sealed, confirmed_at, last_step, failed_count, locked_until, created_at)
VALUES (@user_id, @secret_sealed, @confirmed_at, @last_step, @failed_count, @locked_until, @created_at)
ON CONFLICT (user_id) DO UPDATE
SET secret_sealed = EXCLUDED.secret_sealed,
    confirmed_at = CASE WHEN admin_second_factors.secret_sealed = EXCLUDED.secret_sealed
                        THEN COALESCE(admin_second_factors.confirmed_at, EXCLUDED.confirmed_at)
                        ELSE EXCLUDED.confirmed_at END,
    last_step = CASE WHEN admin_second_factors.secret_sealed = EXCLUDED.secret_sealed
                     THEN GREATEST(admin_second_factors.last_step, EXCLUDED.last_step)
                     ELSE EXCLUDED.last_step END,
    failed_count = CASE WHEN admin_second_factors.secret_sealed = EXCLUDED.secret_sealed
                        THEN GREATEST(admin_second_factors.failed_count, EXCLUDED.failed_count)
                        ELSE EXCLUDED.failed_count END,
    locked_until = CASE WHEN admin_second_factors.secret_sealed = EXCLUDED.secret_sealed
                        THEN GREATEST(admin_second_factors.locked_until, EXCLUDED.locked_until)
                        ELSE EXCLUDED.locked_until END;

-- name: ReplayDeleteSecondFactor :exec
DELETE FROM admin_second_factors WHERE user_id = @user_id;
