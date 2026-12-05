-- M10 -- stored settings sets and what they need around them (mission
-- v0-09 data-model.md, "Tables"). This mission holds the migration lock.
--
-- Expand only (ARCHITECTURE section 20.6): a new table, new nullable or defaulted
-- columns, and one relaxed constraint. Nothing is dropped. Removing DATA_DIR
-- needs no contract step here.
--
-- The file stays ASCII: the two non-ASCII characters in the users comment
-- are written as \u escapes in E'' strings.

-- +goose Up
CREATE TABLE settings_sets (
    id uuid PRIMARY KEY,
    -- 'github:<commit sha>' or 'local:<dir name>'.
    origin text NOT NULL,
    -- {"settings/global.yaml": {...parsed...}, ...}: every data file of the set.
    files jsonb NOT NULL,
    -- The admin's identity, or 'cli:<os user>'.
    loaded_by text NOT NULL,
    loaded_at timestamptz NOT NULL DEFAULT now(),
    active boolean NOT NULL DEFAULT false,
    -- sha256 of the canonical JSON of files. It detects "unchanged" for a
    -- local load, which has no commit.
    content_hash text NOT NULL
);

-- Exactly one active set, enforced by the database, not by code alone.
CREATE UNIQUE INDEX settings_sets_one_active ON settings_sets (active) WHERE active;

COMMENT ON TABLE settings_sets IS
    'Validated settings sets (v0-09). Earlier sets are kept for audit; the '
    'partial unique index settings_sets_one_active allows exactly one active.';

-- techlatam_app (created in 00008) may read, add a set and switch the
-- active flag; nothing else, so a stored set can never be edited or deleted.
GRANT SELECT, INSERT ON settings_sets TO techlatam_app;
GRANT UPDATE (active) ON settings_sets TO techlatam_app;

ALTER TABLE jobs
    ADD COLUMN skip_reason jsonb,
    ADD COLUMN settings_set_id uuid REFERENCES settings_sets (id),
    ADD COLUMN department text CONSTRAINT jobs_department_length CHECK (char_length(department) <= 200),
    ADD COLUMN language text CONSTRAINT jobs_language_length CHECK (char_length(language) <= 8);

COMMENT ON COLUMN jobs.skip_reason IS
    'Null = not skipped. Otherwise {setting, layer, value, settings_set_id}: '
    'the first rule of the active settings set that skips this job.';

-- A CLI run has no user row: it is recorded by actor ('cli:<os user>'). An
-- HTTP run carries the admin's user id. One of the two is always present.
ALTER TABLE admin_audit
    ALTER COLUMN admin_user_id DROP NOT NULL,
    ADD COLUMN actor text NOT NULL DEFAULT '',
    ADD CONSTRAINT admin_audit_has_actor CHECK (admin_user_id IS NOT NULL OR actor <> '');

-- +goose StatementBegin
COMMENT ON TABLE users IS
    E'One row per account. No role/is_admin column: admins are the verified emails in the data repo\'s global settings (admin_emails), decided once per request by the auth middleware behind one seam (ARCHITECTURE \u00a716). Adding a role column here would create a second, drifting authority \u2014 do not add one.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
COMMENT ON TABLE users IS
    E'One row per account. No role/is_admin column: the Cognito "admin" group (cognito:groups claim) is the only source of truth for authorization (ARCHITECTURE \u00a716). Adding a role column here would create a second, drifting authority \u2014 do not add one.';
-- +goose StatementEnd

-- Rows written by the CLI have no user id, so they cannot satisfy the old
-- NOT NULL. Down never deletes audit rows: it refuses, and because this
-- migration is transactional the refusal also rolls back the comment above.
-- +goose StatementBegin
DO $$
DECLARE
    n bigint;
BEGIN
    SELECT count(*) INTO n FROM admin_audit WHERE admin_user_id IS NULL;
    IF n > 0 THEN
        RAISE EXCEPTION '% admin_audit rows have no user id (CLI actors); down to 9 refused', n;
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE admin_audit
    DROP CONSTRAINT admin_audit_has_actor,
    DROP COLUMN actor,
    ALTER COLUMN admin_user_id SET NOT NULL;

ALTER TABLE jobs
    DROP COLUMN language,
    DROP COLUMN department,
    DROP COLUMN settings_set_id,
    DROP COLUMN skip_reason;

DROP TABLE settings_sets;
