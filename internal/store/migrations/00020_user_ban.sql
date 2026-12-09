-- M20 -- ban a user (v0-25). Expand only: the status CHECK is widened and three nullable columns and one index are
-- added; nothing is removed or rewritten.

-- +goose Up
ALTER TABLE users DROP CONSTRAINT users_status_check;
ALTER TABLE users ADD CONSTRAINT users_status_check
    CHECK (status IN ('active', 'waitlist', 'paused', 'banned', 'deleted'));

ALTER TABLE users ADD COLUMN status_before_ban text
    CONSTRAINT users_status_before_ban_check CHECK (status_before_ban IN ('active', 'waitlist', 'paused'));
ALTER TABLE users ADD COLUMN banned_at timestamptz;
ALTER TABLE users ADD COLUMN cognito_username text;

COMMENT ON COLUMN users.status_before_ban IS
    'The status the account had when it was banned; an unban restores it. NULL unless the account is banned.';
COMMENT ON COLUMN users.cognito_username IS
    'The identity provider user name (cognito:username) as read from the account''s own verified sign-in token. '
    'An opaque id, not contact data. The ban sign-out is the only reader. NULL until the account signs in again.';

-- Email suggestions on the admin Users page: a case-insensitive prefix match.
CREATE INDEX users_email_prefix_idx ON users (lower(email) text_pattern_ops);

-- +goose Down
DROP INDEX users_email_prefix_idx;
ALTER TABLE users DROP COLUMN cognito_username;
ALTER TABLE users DROP COLUMN banned_at;
ALTER TABLE users DROP COLUMN status_before_ban;
ALTER TABLE users DROP CONSTRAINT users_status_check;
-- Fails while any row is banned, on purpose: a ban is not silently forgotten.
ALTER TABLE users ADD CONSTRAINT users_status_check
    CHECK (status IN ('active', 'waitlist', 'paused', 'deleted'));
