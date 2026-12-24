-- M37 -- v1-60: when a tracked job first reached applied, interview or offer, so the CV statistics tab can place each
-- application in a time window. Set once by UpsertUserJobStatus and never changed after that, whatever the status
-- becomes. Jobs tracked before this release keep NULL: there is no backfill, so they fall in no window.
--
-- Expand only: one nullable column.

-- +goose Up
ALTER TABLE user_jobs ADD COLUMN applied_at timestamptz;

COMMENT ON COLUMN user_jobs.applied_at IS
    'When the job first reached applied, interview or offer; set once, never changed. NULL for jobs tracked before '
    'this column existed (no backfill, v1-60). Product data, not consent-scoped; deleted with the row.';

-- +goose Down
ALTER TABLE user_jobs DROP COLUMN applied_at;
