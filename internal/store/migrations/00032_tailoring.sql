-- M32 -- CV tailoring (F22, v1-37). A tailoring is for a shared job or for the caller's own added job (F18), never both:
-- added_job_id joins job_id under a CHECK. job_id was already nullable (00007), so only the new column and the CHECK are
-- added. The spend ledger gets its third purpose, 'tailoring', which the monthly tailoring allowance counts (a
-- withdrawal deletes tailorings rows but leaves the ledger, so withdraw then re-grant cannot reset the allowance).
-- tailorings never holds content: only the hash (00007).
--
-- Expand only: one nullable column, a CHECK that every existing row satisfies, and a wider purpose CHECK.

-- +goose Up
ALTER TABLE tailorings
    ADD COLUMN added_job_id uuid REFERENCES added_jobs (id) ON DELETE CASCADE,
    ADD CONSTRAINT tailorings_one_job_check CHECK ((job_id IS NULL) <> (added_job_id IS NULL));

ALTER TABLE ai_usage
    DROP CONSTRAINT ai_usage_purpose_check,
    ADD CONSTRAINT ai_usage_purpose_check CHECK (purpose IN ('cv_read', 'ai_rank', 'tailoring'));

-- +goose Down
DELETE FROM ai_usage WHERE purpose = 'tailoring';
ALTER TABLE ai_usage
    DROP CONSTRAINT ai_usage_purpose_check,
    ADD CONSTRAINT ai_usage_purpose_check CHECK (purpose IN ('cv_read', 'ai_rank'));

DELETE FROM tailorings WHERE added_job_id IS NOT NULL;
ALTER TABLE tailorings
    DROP CONSTRAINT tailorings_one_job_check,
    DROP COLUMN added_job_id;
