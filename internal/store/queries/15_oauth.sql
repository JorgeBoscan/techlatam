-- Mission v0-23: OAuth 2.1 for MCP clients. Times come in as parameters (the service's clock), so expiry is testable.

-- name: CreateOAuthClient :one
INSERT INTO oauth_clients (id, name, redirect_uris)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetOAuthClient :one
SELECT * FROM oauth_clients WHERE id = $1;

-- name: CountOAuthClientsSince :one
SELECT count(*) FROM oauth_clients WHERE created_at >= $1;

-- PruneUnusedOAuthClients deletes clients registered before the cutoff that no connection ever referenced.
-- name: PruneUnusedOAuthClients :execrows
DELETE FROM oauth_clients c
WHERE c.created_at < $1
  AND NOT EXISTS (SELECT 1 FROM api_tokens t WHERE t.client_id = c.id);

-- name: TouchOAuthClient :exec
UPDATE oauth_clients SET last_used_at = $2 WHERE id = $1;

-- name: CreateOAuthRequest :exec
INSERT INTO oauth_requests (id, client_id, redirect_uri, code_challenge, state, scope, resource, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- GetPendingOAuthRequest is a request nobody has approved or denied yet and that has not expired.
-- name: GetPendingOAuthRequest :one
SELECT r.id, r.redirect_uri, r.scope, r.expires_at, c.name AS client_name
FROM oauth_requests AS r
JOIN oauth_clients AS c ON c.id = r.client_id
WHERE r.id = $1
  AND r.denied_at IS NULL
  AND r.user_id IS NULL
  AND r.expires_at > $2;

-- ApproveOAuthRequest decides once: a second call, a denied or an expired request returns no row.
-- name: ApproveOAuthRequest :one
UPDATE oauth_requests
SET user_id = $2, code_hash = $3, code_expires_at = $4, second_factor_verified = $6
WHERE id = $1
  AND user_id IS NULL
  AND denied_at IS NULL
  AND expires_at > $5
RETURNING redirect_uri, state;

-- name: DenyOAuthRequest :one
UPDATE oauth_requests
SET denied_at = $2
WHERE id = $1
  AND user_id IS NULL
  AND denied_at IS NULL
  AND expires_at > $2
RETURNING redirect_uri, state;

-- UseOAuthCode burns the code atomically: only the first caller gets the row.
-- name: UseOAuthCode :one
UPDATE oauth_requests
SET used_at = $2
WHERE code_hash = $1
  AND used_at IS NULL
RETURNING *;

-- GetOAuthRequestByCodeHash finds an already used code, to revoke the connection it issued (replay).
-- name: GetOAuthRequestByCodeHash :one
SELECT * FROM oauth_requests WHERE code_hash = $1;

-- Creates the connection (carrying the approval's second_factor_verified) and links the authorization request to it in one statement, so a failure leaves neither.
-- name: CreateOAuthToken :exec
WITH t AS (
    INSERT INTO api_tokens (id, user_id, name, hash, client_id, scope, expires_at, refresh_hash, refresh_expires_at,
                            admin_second_factor)
    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9,
            (SELECT second_factor_verified FROM oauth_requests WHERE oauth_requests.id = sqlc.arg(request_id)))
    RETURNING id
)
UPDATE oauth_requests SET token_id = (SELECT id FROM t) WHERE oauth_requests.id = sqlc.arg(request_id);

-- RotateOAuthRefresh replaces the access and refresh token in one statement. No row: unknown, already used, revoked,
-- expired, another client's, or an owner who is no longer active.
-- name: RotateOAuthRefresh :one
UPDATE api_tokens
SET hash = sqlc.arg(new_hash),
    expires_at = sqlc.arg(new_expires_at),
    previous_refresh_hash = refresh_hash,
    refresh_hash = sqlc.arg(new_refresh_hash),
    refresh_expires_at = sqlc.arg(new_refresh_expires_at)
WHERE refresh_hash = sqlc.arg(old_refresh_hash)
  AND client_id = sqlc.arg(client_id)
  AND revoked_at IS NULL
  AND refresh_expires_at > sqlc.arg(now)
  AND user_id IN (SELECT id FROM users WHERE status = 'active')
RETURNING id;

-- RevokeOAuthByPreviousRefresh ends the connection whose previous refresh token was presented again (reuse).
-- name: RevokeOAuthByPreviousRefresh :execrows
UPDATE api_tokens
SET revoked_at = $2
WHERE previous_refresh_hash = $1
  AND revoked_at IS NULL;

-- RevokeOAuthToken ends the connection a client's access or refresh token belongs to.
-- name: RevokeOAuthToken :execrows
UPDATE api_tokens
SET revoked_at = $3
WHERE (hash = $1 OR refresh_hash = $1)
  AND client_id = $2
  AND revoked_at IS NULL;

-- name: RevokeTokenByID :exec
UPDATE api_tokens SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL;

-- name: PruneExpiredOAuthRequests :exec
DELETE FROM oauth_requests WHERE expires_at < $1;
