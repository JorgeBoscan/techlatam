-- M8 — admin audit (ARCHITECTURE §15, §16; data-model.md M8).
--
-- `admin_audit` must be insert-only for the application role. That
-- property is enforced here by a database GRANT, not by a trigger or by
-- application-code discipline alone: a dedicated, non-owner role
-- (`techlatam_app`) is granted INSERT and SELECT and explicitly NOT
-- granted UPDATE or DELETE. The migration owner (whichever role applies
-- migrations) remains the table owner and keeps full privileges, which is
-- expected — the guarantee this migration makes is about the application
-- role, not about database administration.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'techlatam_app') THEN
        -- NOLOGIN: nothing connects over the network as this role in v0;
        -- it exists purely to hold the grants this migration tests. A
        -- superuser (the role that applies migrations) can SET ROLE to it
        -- without a password. Roles are cluster-level, not per-database,
        -- so this guard is required for idempotent re-apply, not optional
        -- decoration: dropping and recreating the test database does not
        -- drop cluster-level roles.
        CREATE ROLE techlatam_app NOLOGIN;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE admin_audit (
    id uuid PRIMARY KEY,
    -- RESTRICT, not CASCADE: this is the one deliberate exception to the
    -- "every FK to users(id) cascades" convention (data-model.md §2,
    -- M8 [added]). An audit trail that disappears when an admin's account
    -- is deleted is not an audit trail. Deleting an admin account that has
    -- audit rows therefore requires an explicit decision later (not made
    -- in this mission) — this is intentional, not an oversight.
    admin_user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    action text NOT NULL,
    target_type text NOT NULL,
    target_id text,
    -- F11 requires every admin action to carry a reason
    -- (data-model.md M8 [added]).
    reason text NOT NULL,
    details_json jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE admin_audit IS
    'Insert-only for the application role (techlatam_app): granted INSERT '
    'and SELECT, never UPDATE or DELETE. admin_user_id is ON DELETE '
    'RESTRICT, the one deliberate exception to this mission''s '
    'cascade-on-user-delete convention, because an audit trail must '
    'outlive the admin account it was written by.';

-- USAGE on the schema is required just to reach the table at all; it
-- grants no table-level privilege by itself. Postgres 17's default
-- database does not grant schema USAGE to a freshly created role, so
-- without this grant techlatam_app could not even attempt an INSERT (it
-- would fail with "permission denied for schema public" before the
-- table-level grant is ever consulted).
GRANT USAGE ON SCHEMA public TO techlatam_app;
GRANT INSERT, SELECT ON admin_audit TO techlatam_app;
-- UPDATE and DELETE are deliberately NOT granted. Their absence, not a
-- trigger, is what makes this table insert-only for techlatam_app.

-- +goose Down
REVOKE INSERT, SELECT ON admin_audit FROM techlatam_app;
REVOKE USAGE ON SCHEMA public FROM techlatam_app;
DROP TABLE admin_audit;
DROP ROLE IF EXISTS techlatam_app;
