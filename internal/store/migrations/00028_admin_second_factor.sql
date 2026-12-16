-- Mission admin-totp (release 1.4.0): the admin's second factor, a TOTP secret kept only encrypted, and the sign-in
-- sessions that presented a current code. Expand only: two new tables and two boolean columns with a default.

-- +goose Up
CREATE TABLE admin_second_factors (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    secret_sealed bytea NOT NULL,
    confirmed_at timestamptz,
    last_step bigint NOT NULL DEFAULT 0,
    failed_count integer NOT NULL DEFAULT 0 CHECK (failed_count >= 0),
    locked_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE admin_second_factors IS
    'One TOTP factor per admin. confirmed_at is null while the enrolment is pending. A maintainer reset deletes the row.';
COMMENT ON COLUMN admin_second_factors.secret_sealed IS
    'AES-256-GCM (nonce then ciphertext), the user id as associated data. Never the plain secret.';
COMMENT ON COLUMN admin_second_factors.last_step IS
    'The last accepted RFC 6238 time step: a code from that step or an earlier one is a replay.';

CREATE TABLE admin_verified_sessions (
    user_id uuid NOT NULL REFERENCES admin_second_factors (user_id) ON DELETE CASCADE,
    session_hash bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, session_hash)
);

COMMENT ON TABLE admin_verified_sessions IS
    'Sign-in sessions that presented a current code. session_hash is sha256 of the sign-in token''s origin_jti: the '
    'session id itself is never stored. Expired rows are deleted when the same admin verifies again.';

ALTER TABLE oauth_requests
    ADD COLUMN second_factor_verified boolean NOT NULL DEFAULT false;
ALTER TABLE api_tokens
    ADD COLUMN admin_second_factor boolean NOT NULL DEFAULT false;

COMMENT ON COLUMN oauth_requests.second_factor_verified IS
    'The approving admin session had presented a current code when it approved.';
COMMENT ON COLUMN api_tokens.admin_second_factor IS
    'True only for an OAuth connection issued from an approval with second_factor_verified. Personal tokens: always false.';

-- +goose Down
ALTER TABLE api_tokens DROP COLUMN admin_second_factor;
ALTER TABLE oauth_requests DROP COLUMN second_factor_verified;
DROP TABLE admin_verified_sessions;
DROP TABLE admin_second_factors;
