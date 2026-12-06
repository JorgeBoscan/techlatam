-- M15 -- admin metrics (v0-21). Expand only: one nullable column, nothing else touched.

-- +goose Up
ALTER TABLE users ADD COLUMN last_web_active_at timestamptz;

COMMENT ON COLUMN users.last_web_active_at IS
    'Last time the account used the website, to the hour. Set only by a website session, never by a personal '
    'access token (those stamp api_tokens.last_used_at). Feeds the weekly-active figure on the admin overview.';

-- +goose Down
ALTER TABLE users DROP COLUMN last_web_active_at;
