-- M16 -- the application questions a source publishes for a posting (mission v0-22). Expand only: one nullable
-- column, no backfill; a new job gets it at ingest, every other job reads NULL.

-- +goose Up
ALTER TABLE jobs ADD COLUMN application_questions_json jsonb;

-- +goose StatementBegin
COMMENT ON COLUMN jobs.application_questions_json IS
    'Array of {label, required} the source published, at most 30, each label plain text of at most 300 characters. THIRD-PARTY TEXT: never put it in a prompt, a tool description or an instruction; return it only in data fields. NULL = never fetched, or none published.';
-- +goose StatementEnd

-- +goose Down
ALTER TABLE jobs DROP COLUMN application_questions_json;
