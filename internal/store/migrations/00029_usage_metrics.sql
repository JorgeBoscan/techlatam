-- M29 -- usage metrics (v1-24, F15): the channel of each active day, and the time each funnel milestone was first
-- reached.
--
-- Expand only: one new table, four nullable columns, and a backfill. user_active_days keeps its (user, day) key so the
-- writers of the release before this one keep working during the deploy; the channel lives in its own table, written
-- beside it by the same two activity touches. The milestone columns exist because user_jobs keeps only the current
-- status, so "ever saved" or "ever applied" would be lost on a discard.

-- +goose Up
CREATE TABLE user_channel_days (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day date NOT NULL,
    channel text NOT NULL CHECK (channel IN ('web', 'mcp')),
    PRIMARY KEY (user_id, day, channel)
);

CREATE INDEX user_channel_days_day_channel_idx ON user_channel_days (day, channel);

COMMENT ON TABLE user_channel_days IS
    'One row per user per UTC day per channel the account was active on: web (the website) or mcp (a personal token, '
    'OAuth connections included). Written beside user_active_days. Days before this table existed are only in '
    'user_active_days. Deleted with the account; kept by an admin reset.';

ALTER TABLE users
    ADD COLUMN onboarded_at timestamptz,
    ADD COLUMN first_saved_at timestamptz,
    ADD COLUMN first_applied_at timestamptz,
    ADD COLUMN first_mcp_at timestamptz;

COMMENT ON COLUMN users.onboarded_at IS 'When the profile was first saved (the end of onboarding). Set once.';
COMMENT ON COLUMN users.first_saved_at IS
    'When a job first reached saved or any later status (saved, applied, interview, offer). Set once.';
COMMENT ON COLUMN users.first_applied_at IS
    'When a job first reached applied or any later status (applied, interview, offer). Set once.';
COMMENT ON COLUMN users.first_mcp_at IS 'When a personal token or OAuth connection of the account was first used. Set once.';

-- Backfill from what is stored today. The times are approximate (a row's last update, not its first), which is fine for
-- a funnel by sign-up week.
UPDATE users u
SET onboarded_at = p.updated_at
FROM profiles p
WHERE p.user_id = u.id AND p.prefs_json IS NOT NULL AND p.prefs_json NOT IN ('{}'::jsonb, 'null'::jsonb);

UPDATE users u
SET first_saved_at = s.first_at
FROM (
    SELECT user_id, min(updated_at) AS first_at
    FROM user_jobs
    WHERE status IN ('saved', 'applied', 'interview', 'offer')
    GROUP BY user_id
) s
WHERE s.user_id = u.id;

UPDATE users u
SET first_applied_at = s.first_at
FROM (
    SELECT user_id, min(updated_at) AS first_at
    FROM user_jobs
    WHERE status IN ('applied', 'interview', 'offer')
    GROUP BY user_id
) s
WHERE s.user_id = u.id;

UPDATE users u
SET first_mcp_at = s.first_at
FROM (
    SELECT user_id, min(created_at) AS first_at
    FROM api_tokens
    WHERE last_used_at IS NOT NULL
    GROUP BY user_id
) s
WHERE s.user_id = u.id;

-- Today's channel for every account with recorded activity, as 00026 did for user_active_days: the website when it was
-- active today, MCP when a token was used today.
INSERT INTO user_channel_days (user_id, day, channel)
SELECT id, (now() AT TIME ZONE 'UTC')::date, 'web'
FROM users
WHERE (last_web_active_at AT TIME ZONE 'UTC')::date = (now() AT TIME ZONE 'UTC')::date
ON CONFLICT DO NOTHING;

INSERT INTO user_channel_days (user_id, day, channel)
SELECT DISTINCT user_id, (now() AT TIME ZONE 'UTC')::date, 'mcp'
FROM api_tokens
WHERE (last_used_at AT TIME ZONE 'UTC')::date = (now() AT TIME ZONE 'UTC')::date
ON CONFLICT DO NOTHING;

-- +goose Down
ALTER TABLE users
    DROP COLUMN first_mcp_at,
    DROP COLUMN first_applied_at,
    DROP COLUMN first_saved_at,
    DROP COLUMN onboarded_at;

DROP INDEX user_channel_days_day_channel_idx;
DROP TABLE user_channel_days;
