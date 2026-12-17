-- M31 -- consent_receipts keeps a pseudonymous receipt of every consent record of an account that is deleted or reset
-- (v1-26). The receipt is proof that a consent was given or withdrawn, for the 3 years in which a claim could be made
-- (GDPR 7(1), LGPD art. 8 par. 2; kept for legal claims under GDPR 17(3)(e)), then purged by the daily ingest run.
--
-- It holds no personal field and no reference to any other table: no user id, no email, no foreign key to users, so it
-- survives the account and leads back to nobody. subject_key is the keyed hash of the Google id (internal/subjectkey,
-- the same scheme as ai_usage.subject_key); key_fingerprint names the secret that made it, so the maintainer can match
-- a receipt to a person with the Google id and that secret even after the secret was rotated.
--
-- Expand only: one new table.

-- +goose Up
CREATE TABLE consent_receipts (
    subject_key bytea NOT NULL,
    key_fingerprint text NOT NULL,
    purpose text NOT NULL CHECK (purpose IN ('ai_run', 'tailoring', 'cv_statistics')),
    text_version text NOT NULL,
    granted boolean NOT NULL,
    consented_at timestamptz NOT NULL,
    kept_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE consent_receipts IS
    'Proof of consent kept after an account is deleted or reset: one row per consents row, with the keyed hash of the '
    'Google id instead of the user. Kept for legal claims (GDPR 7(1), LGPD art. 8 par. 2, GDPR 17(3)(e)) for 3 years '
    'from kept_at, then purged by the ingest run. Holds no personal field and references no other table; a test pins '
    'its columns. Never returned by the API, never exported.';
COMMENT ON COLUMN consent_receipts.subject_key IS 'HMAC-SHA256 of the Google id (internal/subjectkey); not reversible.';
COMMENT ON COLUMN consent_receipts.key_fingerprint IS 'Which secret made subject_key (16 hex characters); not the secret.';
COMMENT ON COLUMN consent_receipts.granted IS 'false = the consent was withdrawn.';
COMMENT ON COLUMN consent_receipts.consented_at IS 'consents.created_at of the record this receipt keeps.';
COMMENT ON COLUMN consent_receipts.kept_at IS 'When the receipt was written (deletion or reset); the 3-year clock starts here.';

CREATE INDEX consent_receipts_kept_at_idx ON consent_receipts (kept_at);
CREATE INDEX consent_receipts_subject_key_idx ON consent_receipts (subject_key);

-- +goose Down
DROP TABLE consent_receipts;
