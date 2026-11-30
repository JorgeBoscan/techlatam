-- M1 — identity and access (ARCHITECTURE §15, data-model.md M1).
--
-- Conventions applied uniformly across every migration in this baseline
-- (data-model.md §2): surrogate keys are `uuid` with NO database default
-- (the application supplies the id, so it stays stable across a failed
-- transaction); timestamps are `timestamptz`; enumerated values are `text`
-- with a CHECK rather than a Postgres `enum` type, because adding a value
-- to a CHECK is a backward-compatible expand step under C-007 while
-- altering an `enum` type is not; every foreign key to `users(id)` is
-- `ON DELETE CASCADE` so account deletion (F1/F21) is one statement.

-- +goose Up
CREATE TABLE users (
    id uuid PRIMARY KEY,
    -- Null until a cloud identity exists; AUTH_MODE=dev leaves it null
    -- (data-model.md M1 [added]).
    cognito_sub text UNIQUE,
    email text NOT NULL,
    locale text NOT NULL DEFAULT 'en' CHECK (locale IN ('en', 'es', 'pt')),
    theme text NOT NULL DEFAULT 'system' CHECK (theme IN ('system', 'light', 'dark')),
    status text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'waitlist', 'paused', 'deleted')),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Case-insensitive uniqueness on email (data-model.md M1 [added]: a
-- citext-style unique index rather than the citext extension, so there is
-- no extra extension dependency).
CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email));

-- There is NO `role` or `is_admin` column on this table, and there must
-- never be one. ARCHITECTURE §16 makes a Cognito group (the `admin` group,
-- read from the `cognito:groups` claim) the single source of truth for
-- authorization. A column here would be a second, drifting authority that
-- could disagree with Cognito after a manual database edit or a bug. This
-- is flagged as the single most likely place a later mission "helpfully"
-- adds such a column back — don't.
COMMENT ON TABLE users IS
    'One row per account. No role/is_admin column: the Cognito "admin" group '
    '(cognito:groups claim) is the only source of truth for authorization '
    '(ARCHITECTURE §16). Adding a role column here would create a second, '
    'drifting authority — do not add one.';

CREATE TABLE api_tokens (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- User-chosen label for the token (F1). ARCHITECTURE §15 omits this
    -- column; data-model.md M1 adds it because F1 requires the user to be
    -- able to tell their tokens apart.
    name text NOT NULL,
    -- Only a hash is ever stored (ARCHITECTURE §16). No column on this
    -- table may hold the token's plaintext value.
    hash text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    -- A revoked token is a non-null revoked_at; rows are never deleted on
    -- revocation, so last_used_at stays available for audit after the
    -- fact. Revocation takes effect immediately at query time, not through
    -- a background job (ARCHITECTURE §5).
    revoked_at timestamptz
);

COMMENT ON COLUMN api_tokens.hash IS
    'Only a hash of the personal access token is stored; the plaintext is '
    'never persisted anywhere (ARCHITECTURE §16).';
COMMENT ON COLUMN api_tokens.revoked_at IS
    'Non-null means revoked. Revoked tokens are not deleted so last_used_at '
    'stays auditable; revocation is checked at query time (one-way state, '
    'ARCHITECTURE §5).';

-- +goose Down
DROP TABLE api_tokens;
DROP TABLE users;
