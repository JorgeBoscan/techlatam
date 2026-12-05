-- M11 -- the job board's own employer id, kept beside the job (mission v0-09).
--
-- A Get on Board company entry in the settings matches the employer's id
-- (`getonbrd: 1234`), not the name that companies.board holds for a board job.
-- Expand only (ARCHITECTURE section 20.6): one nullable column, no backfill. A job
-- stored before this migration has none, and falls back to companies.board.

-- +goose Up
ALTER TABLE jobs ADD COLUMN employer_id text;

-- +goose Down
ALTER TABLE jobs DROP COLUMN employer_id;
