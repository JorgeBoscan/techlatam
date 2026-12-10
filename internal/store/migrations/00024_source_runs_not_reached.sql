-- M24 -- source_runs learns "not reached" and "skipped" (v0-40). A source whose tasks the run never dispatched is
-- recorded as outcome 'not_reached' (non-ok, so it carries an error and is retried the same day), and last_skipped_at
-- is when a later run last skipped the source because it had already finished ok that UTC day.
--
-- Expand only: the CHECK is widened and one nullable column is added; nothing is rewritten or dropped.

-- +goose Up
ALTER TABLE source_runs DROP CONSTRAINT source_runs_outcome_check;
ALTER TABLE source_runs ADD CONSTRAINT source_runs_outcome_check
    CHECK (outcome IN ('ok', 'failed', 'partial', 'not_reached'));
ALTER TABLE source_runs ADD COLUMN last_skipped_at timestamptz;

COMMENT ON COLUMN source_runs.outcome IS
    'ok | failed | partial | not_reached. partial is a source some of whose replies failed, or some of whose '
    'tasks the run never dispatched; not_reached is a source none of whose tasks were dispatched. Neither '
    'describes a source that answered, so neither may suppress closure for the targets that did (FR-014).';
COMMENT ON COLUMN source_runs.last_skipped_at IS
    'When a run last skipped this source because it had finished ok earlier that UTC day (resume). Null if never.';

-- +goose Down
-- The narrower CHECK has no 'not_reached': those rows become 'failed' (a non-ok outcome needs an error text) first.
UPDATE source_runs SET outcome = 'failed', error = COALESCE(error, 'not reached') WHERE outcome = 'not_reached';
ALTER TABLE source_runs DROP COLUMN last_skipped_at;
ALTER TABLE source_runs DROP CONSTRAINT source_runs_outcome_check;
ALTER TABLE source_runs ADD CONSTRAINT source_runs_outcome_check CHECK (outcome IN ('ok', 'failed', 'partial'));
