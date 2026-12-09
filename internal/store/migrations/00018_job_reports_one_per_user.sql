-- M17 -- one report per user per job (maintainer decision 2026-12-07). job_reports has never been deployed, so
-- there are no rows to clean up: a plain unique constraint, and if it ever fails at migrate it fails loudly. The
-- note column stays, unused (expand only).

-- +goose Up
ALTER TABLE job_reports ADD CONSTRAINT job_reports_user_job_key UNIQUE (user_id, job_id);

-- +goose Down
ALTER TABLE job_reports DROP CONSTRAINT job_reports_user_job_key;
