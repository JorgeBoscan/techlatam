-- M16 -- added jobs keep their own discard reason and get an owner/date index (v0-24, F18). Expand only: one
-- nullable column and one index. The number follows main's last migration at the time of writing and is
-- renumbered at the mission's final merge check.

-- +goose Up
ALTER TABLE added_jobs ADD COLUMN discard_reason text;

COMMENT ON COLUMN added_jobs.discard_reason IS
    'The owner''s reason for discarding the job; kept only while status is discarded (same rule as user_jobs).';

-- Serves the daily and total counts of one user's adds (internal/limits, internal/addedjobs).
CREATE INDEX added_jobs_user_created_idx ON added_jobs (user_id, created_at);

-- +goose Down
DROP INDEX added_jobs_user_created_idx;
ALTER TABLE added_jobs DROP COLUMN discard_reason;
