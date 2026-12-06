-- M14 -- account rights (v0-19). Expand only: one new table, nothing else touched.

-- +goose Up
CREATE TABLE deleted_subjects (
    cognito_sub text PRIMARY KEY,
    deleted_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE deleted_subjects IS
    'Opaque sign-in subjects of deleted accounts. Holds no email, name or other contact data. It exists only so '
    'a sign-in token issued before the deletion cannot re-create the account; a row counts for one ID-token '
    'lifetime and is purged on later deletions and sign-ups.';

-- +goose Down
DROP TABLE deleted_subjects;
