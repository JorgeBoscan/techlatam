-- v1-33 consent history (F21): the caller's own consent records, newest first.
-- The LIMIT bounds the response size (the contract's maxItems holds the same number); it is not a product setting.
-- name: ListMyConsents :many
SELECT purpose, granted, text_version, created_at FROM consents
WHERE user_id = sqlc.arg(user_id)
ORDER BY created_at DESC, id DESC
LIMIT 500;
