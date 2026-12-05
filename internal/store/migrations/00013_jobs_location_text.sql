-- M13 -- the source's own place text, kept beside the job so it can be served
-- as Job.location. Expand only: one nullable column, no backfill; a job gets
-- it on its next ingest.

-- +goose Up
ALTER TABLE jobs ADD COLUMN location_text text;

-- +goose Down
ALTER TABLE jobs DROP COLUMN location_text;
