-- M2 — profile and consent (ARCHITECTURE §15, data-model.md M2).

-- +goose Up
CREATE TABLE profiles (
    -- One current profile per user: user_id is the primary key (not a
    -- separate surrogate id). This is what makes "keep every accepted
    -- CV-part change in profile_history without duplicating the current
    -- row" possible — profiles always holds exactly the latest state.
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    cv_json jsonb NOT NULL,
    prefs_json jsonb NOT NULL,
    schema_version text NOT NULL,
    cv_uploaded_at timestamptz,
    correction_until timestamptz,
    next_cv_upload_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON COLUMN profiles.cv_json IS
    'Validated at the application layer against the CV part of profile.v1 '
    '(schemas/profile.v1.json) — the schema authority is that JSON Schema, '
    'not a database constraint (ARCHITECTURE §5).';
COMMENT ON COLUMN profiles.prefs_json IS
    'Validated at the application layer against the preferences part of '
    'profile.v1 (schemas/profile.v1.json), including min_salary — the '
    'schema authority is that JSON Schema, not a database constraint.';

CREATE TABLE profile_history (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    cv_json jsonb NOT NULL,
    schema_version text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE profile_history IS
    'Append-only prior CV parts, one row per accepted change. No UPDATE or '
    'DELETE by the application role except as part of account deletion.';

CREATE TABLE user_prefs (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    weights_json jsonb,
    digest_enabled boolean NOT NULL DEFAULT false,
    threshold int,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE consents (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose text NOT NULL CHECK (purpose IN ('ai_run', 'tailoring', 'cv_statistics')),
    granted boolean NOT NULL,
    text_version text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE consents IS
    'Append-only history; the latest row per (user_id, purpose) is the '
    'current state. Withdrawal is a new row with granted = false — this '
    'table is never UPDATEd by the application role.';

-- "Current consent per purpose" is one index lookup rather than a scan
-- (data-model.md M2 [added]).
CREATE INDEX consents_user_purpose_created_at_idx
    ON consents (user_id, purpose, created_at DESC);

-- +goose Down
DROP TABLE consents;
DROP TABLE user_prefs;
DROP TABLE profile_history;
DROP TABLE profiles;
