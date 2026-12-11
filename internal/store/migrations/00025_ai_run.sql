-- M25 -- the monthly AI run (F12, v0-42): rankings that run out of request, and a usage ledger that survives the
-- account.
--
-- Expand only. ai_rankings gains a status (existing rows are finished rankings, so they default to 'done'), an error
-- code, a finish time and the subject key (an HMAC of the person's Google id, stored when the ranking starts so the
-- out-of-request job, which has no request identity, can write its ledger rows; the purge clears it after the month).
-- The vote accepts 'same'.
-- One ranking per user, and one per person, may be running at a time.
--
-- ai_usage keeps its rows when the user is deleted (user_id becomes nullable, ON DELETE SET NULL), so this month's
-- global spend never shrinks. subject_key lets the monthly allowance be counted per person across account deletion;
-- the purge in 25_ai_run.sql clears it from past months. cost_usd gets more decimals: one call costs a few hundredths
-- of a cent, which numeric(10,4) would round away.

-- +goose Up
ALTER TABLE ai_rankings
    ADD COLUMN status text NOT NULL DEFAULT 'done' CHECK (status IN ('running', 'done', 'failed')),
    ADD COLUMN error_code text,
    ADD COLUMN finished_at timestamptz,
    ADD COLUMN subject_key bytea;

ALTER TABLE ai_rankings DROP CONSTRAINT ai_rankings_vote_check;
ALTER TABLE ai_rankings ADD CONSTRAINT ai_rankings_vote_check
    CHECK (vote IN ('ai', 'algo', 'same') OR vote IS NULL);

CREATE UNIQUE INDEX ai_rankings_one_running_per_user ON ai_rankings (user_id) WHERE status = 'running';
CREATE UNIQUE INDEX ai_rankings_one_running_per_subject ON ai_rankings (subject_key) WHERE status = 'running';
CREATE INDEX ai_rankings_user_created_idx ON ai_rankings (user_id, created_at DESC);

COMMENT ON COLUMN ai_rankings.subject_key IS
    'HMAC of the person''s Google id, stored when the ranking starts; cleared by the purge after the month. Never the Google id itself.';

ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_user_id_fkey;
ALTER TABLE ai_usage ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE SET NULL;

ALTER TABLE ai_usage
    ADD COLUMN subject_key bytea,
    ADD COLUMN ai_ranking_id uuid REFERENCES ai_rankings (id) ON DELETE SET NULL,
    ADD COLUMN succeeded boolean NOT NULL DEFAULT true,
    ADD CONSTRAINT ai_usage_purpose_check CHECK (purpose IN ('cv_read', 'ai_rank'));

ALTER TABLE ai_usage ALTER COLUMN cost_usd TYPE numeric(12, 8);

CREATE INDEX ai_usage_subject_key_created_idx ON ai_usage (subject_key, created_at);

COMMENT ON COLUMN ai_usage.subject_key IS
    'HMAC of the person''s Google id (abuse prevention: the monthly allowance survives account deletion). Cleared '
    'from rows of past months by the purge. Never the Google id itself.';

-- +goose Down
DROP INDEX ai_usage_subject_key_created_idx;
ALTER TABLE ai_usage ALTER COLUMN cost_usd TYPE numeric(10, 4);
ALTER TABLE ai_usage
    DROP CONSTRAINT ai_usage_purpose_check,
    DROP COLUMN succeeded,
    DROP COLUMN ai_ranking_id,
    DROP COLUMN subject_key;
DELETE FROM ai_usage WHERE user_id IS NULL;
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_user_id_fkey;
ALTER TABLE ai_usage ALTER COLUMN user_id SET NOT NULL;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;

DROP INDEX ai_rankings_user_created_idx;
DROP INDEX ai_rankings_one_running_per_subject;
DROP INDEX ai_rankings_one_running_per_user;
UPDATE ai_rankings SET vote = 'algo' WHERE vote = 'same';
ALTER TABLE ai_rankings DROP CONSTRAINT ai_rankings_vote_check;
ALTER TABLE ai_rankings ADD CONSTRAINT ai_rankings_vote_check CHECK (vote IN ('ai', 'algo') OR vote IS NULL);
ALTER TABLE ai_rankings
    DROP COLUMN subject_key,
    DROP COLUMN finished_at,
    DROP COLUMN error_code,
    DROP COLUMN status;
