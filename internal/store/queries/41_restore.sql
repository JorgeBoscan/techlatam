-- v1-69 database restore (docs: infra/RUNBOOK.md "Restore the database"). `admin restore-check --since T` counts what a
-- restore to T undoes, one count per kind and never an id, run against the side that still holds those changes (the
-- live branch before promotion, the backup branch after it). Every query is a read-only count; no row value comes back.

-- Accounts deleted after T. deleted_subjects.deleted_at is set by InsertDeletedSubject when the account is deleted
-- (internal/account/delete.go). The tombstone is purged on later deletions and sign-ups once older than the ID-token
-- lifetime, so this count can be lower than the real number.
-- name: CountDeletedSince :one
SELECT count(*) FROM deleted_subjects WHERE deleted_at > sqlc.arg('since')::timestamptz;

-- Accounts created after T: users.created_at.
-- name: CountAccountsCreatedSince :one
SELECT count(*) FROM users WHERE created_at > sqlc.arg('since')::timestamptz;

-- Consent withdrawals after T: a withdrawal is a new consents row with granted = false (migration 00002).
-- name: CountWithdrawalsSince :one
SELECT count(*) FROM consents WHERE NOT granted AND created_at > sqlc.arg('since')::timestamptz;

-- Bans after T: users.banned_at, set by BanUser (internal/account/ban.go). An unban clears it, so a ban that was lifted
-- again is not counted.
-- name: CountBansSince :one
SELECT count(*) FROM users WHERE banned_at > sqlc.arg('since')::timestamptz;

-- Admin account resets after T: the admin_audit rows of the reset action 'user.reset' (internal/account/reset.go).
-- name: CountResetsSince :one
SELECT count(*) FROM admin_audit WHERE action = 'user.reset' AND created_at > sqlc.arg('since')::timestamptz;

-- Token revocations after T: api_tokens.revoked_at (ban, revoke in the settings page, disconnecting an OAuth client).
-- name: CountRevocationsSince :one
SELECT count(*) FROM api_tokens WHERE revoked_at > sqlc.arg('since')::timestamptz;

-- OAuth refresh rotations after T have no reliable column: a rotation overwrites api_tokens.refresh_hash and keeps no
-- timestamp (migration 00019), and RotateOAuthRefresh does not touch last_used_at either. The count is therefore only a
-- rough guide, not a bound: the OAuth connections (client_id set) used after T, by last_used_at. It can be higher than
-- the real number (used but not rotated) and lower (rotated and not used since). The runbook copies the rotated hashes
-- back from the backup branch for the connections it counts.
-- name: CountOAuthConnectionsUsedSince :one
SELECT count(*) FROM api_tokens WHERE client_id IS NOT NULL AND last_used_at > sqlc.arg('since')::timestamptz;

-- AI usage rows after T: ai_usage.created_at.
-- name: CountAIUsageSince :one
SELECT count(*) FROM ai_usage WHERE created_at > sqlc.arg('since')::timestamptz;

-- Admin audit rows after T: admin_audit.created_at.
-- name: CountAdminAuditSince :one
SELECT count(*) FROM admin_audit WHERE created_at > sqlc.arg('since')::timestamptz;

-- Consent receipt rows after T: consent_receipts.kept_at (the day the receipt was kept, migration 00031).
-- name: CountConsentReceiptsSince :one
SELECT count(*) FROM consent_receipts WHERE kept_at > sqlc.arg('since')::timestamptz;

-- One audit row written by the maintainer's command line, for an action with no user behind it (`admin record-restore`).
-- Same shape as InsertSecondFactorAudit, but the target type is a parameter.
-- name: InsertCLIAudit :exec
INSERT INTO admin_audit (id, actor, action, target_type, target_id, reason)
VALUES (gen_random_uuid(), sqlc.arg('actor'), sqlc.arg('action'), sqlc.arg('target_type'), sqlc.arg('target_id'),
        sqlc.arg('reason'));
