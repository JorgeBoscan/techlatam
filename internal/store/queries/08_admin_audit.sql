-- M8 — admin audit. Shape proved: INSERT ... RETURNING on the audit
-- table. Proves generation only, not a feature (C-002); the insert-only
-- grant is tested separately in migrations_test.go, not through this
-- generated query.

-- name: CreateAdminAuditEntry :one
INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, details_json)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, created_at;
