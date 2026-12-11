-- M26 -- AI run abuse controls (v1-01): the days a person was active, and the people an admin let past the eligibility
-- gate.
--
-- Expand only: two new tables and one index. user_active_days gets one row per user per UTC day, written by the two
-- activity touches (website, and personal token: an OAuth connection is a personal token too) that already rate-limit
-- themselves. ai_grants has no granted_by and no note column on purpose: the account export dumps every column with a
-- foreign key to users, and who granted it, when and why belong in admin_audit, not in the person's own data.

-- +goose Up
CREATE TABLE user_active_days (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day date NOT NULL,
    PRIMARY KEY (user_id, day)
);

COMMENT ON TABLE user_active_days IS
    'One row per user per UTC day the account was active (website, or a personal token, OAuth connections included). '
    'Counted by the AI run eligibility gate. Deleted with the account; kept by an admin reset.';

CREATE TABLE ai_grants (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    granted_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE ai_grants IS
    'Users an admin let past the AI run eligibility gate. Revoking deletes the row; the actor and note are in '
    'admin_audit. Deleted with the account; kept by an admin reset.';

-- Today's date (UTC) for every account with any recorded activity (the website, or a personal token, which is also how
-- an OAuth connection is used: oauth_clients has no user), so the gate does not lock out people who were already active
-- before it shipped.
INSERT INTO user_active_days (user_id, day)
SELECT u.id, (now() AT TIME ZONE 'UTC')::date
FROM users u
WHERE u.last_web_active_at IS NOT NULL
   OR EXISTS (SELECT 1 FROM api_tokens t WHERE t.user_id = u.id AND t.last_used_at IS NOT NULL)
ON CONFLICT DO NOTHING;

-- The admin list is keyset-paged newest first, and "created today" and the new-account cap read the same column.
CREATE INDEX users_created_at_idx ON users (created_at DESC, id DESC);

-- +goose Down
DROP INDEX users_created_at_idx;
DROP TABLE ai_grants;
DROP TABLE user_active_days;
