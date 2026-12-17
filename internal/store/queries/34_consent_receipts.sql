-- v1-26 consent receipts: a pseudonymous proof of consent kept when an account is deleted or reset (docs/PRD.md,
-- "Account deletion"). The table has no user column; a receipt is found again from the Google id and the secret named by its
-- fingerprint (internal/subjectkey).

-- name: KeepConsentReceipts :execrows
-- One INSERT ... SELECT from the user's consents rows. Runs in the deletion or reset transaction, before the rows go.
INSERT INTO consent_receipts (subject_key, key_fingerprint, purpose, text_version, granted, consented_at)
SELECT @subject_key::bytea, @key_fingerprint::text, c.purpose, c.text_version, c.granted, c.created_at
FROM consents c
WHERE c.user_id = @user_id;

-- name: PurgeConsentReceipts :execrows
-- Removes receipts kept before the cut-off; the daily ingest run calls it with now minus the retention.
DELETE FROM consent_receipts WHERE kept_at < @kept_before;

-- name: FindConsentReceipts :many
-- A person's receipts, from the hash of their Google id (the maintainer's matching, and the tests).
SELECT subject_key, key_fingerprint, purpose, text_version, granted, consented_at, kept_at
FROM consent_receipts
WHERE subject_key = @subject_key
ORDER BY consented_at, purpose;
