-- +goose Up
-- Mission v0-23: OAuth 2.1 sign-in for MCP clients. One oauth_clients row per registered client, one
-- oauth_requests row per authorization attempt, and each grant is one api_tokens row (a "connection").

CREATE TABLE oauth_clients (
    id text PRIMARY KEY,
    name text NOT NULL,
    redirect_uris text[] NOT NULL CHECK (cardinality(redirect_uris) BETWEEN 1 AND 5),
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);

COMMENT ON TABLE oauth_clients IS
    'Dynamically registered OAuth clients (public clients, no secret). Holds no user data. Unused rows are pruned.';

CREATE TABLE oauth_requests (
    id uuid PRIMARY KEY,
    client_id text NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    redirect_uri text NOT NULL,
    code_challenge text NOT NULL,
    state text CHECK (char_length(state) <= 1000),
    scope text NOT NULL,
    resource text NOT NULL,
    expires_at timestamptz NOT NULL,
    user_id uuid REFERENCES users (id) ON DELETE CASCADE,
    code_hash text UNIQUE,
    code_expires_at timestamptz,
    used_at timestamptz,
    token_id uuid REFERENCES api_tokens (id) ON DELETE SET NULL,
    denied_at timestamptz
);

CREATE INDEX oauth_requests_expires_at_idx ON oauth_requests (expires_at);

COMMENT ON COLUMN oauth_requests.code_hash IS
    'Only a hash of the one-time authorization code is stored; the plaintext is never persisted.';
COMMENT ON COLUMN oauth_requests.state IS
    'The client''s opaque state, returned verbatim. Client-controlled text: never logged, never exported.';

ALTER TABLE api_tokens
    ADD COLUMN client_id text REFERENCES oauth_clients (id) ON DELETE CASCADE,
    ADD COLUMN scope text,
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN refresh_hash text UNIQUE,
    ADD COLUMN previous_refresh_hash text UNIQUE,
    ADD COLUMN refresh_expires_at timestamptz;

COMMENT ON COLUMN api_tokens.client_id IS
    'Null for a personal access token; set for an OAuth connection.';
COMMENT ON COLUMN api_tokens.expires_at IS
    'Access token expiry for an OAuth connection. Null means never (personal tokens).';
COMMENT ON COLUMN api_tokens.refresh_hash IS
    'Only a hash of the current refresh token is stored; the plaintext is never persisted.';
COMMENT ON COLUMN api_tokens.previous_refresh_hash IS
    'Only a hash of the previous refresh token is stored, to detect its reuse; the plaintext is never persisted.';

-- +goose Down
ALTER TABLE api_tokens
    DROP COLUMN refresh_expires_at,
    DROP COLUMN previous_refresh_hash,
    DROP COLUMN refresh_hash,
    DROP COLUMN expires_at,
    DROP COLUMN scope,
    DROP COLUMN client_id;
DROP TABLE oauth_requests;
DROP TABLE oauth_clients;
