-- M29 -- source_runs keeps the failed targets of its run (v1-25). One structured entry per failed board or company:
-- {target, kind, status?, at}, fixed kinds and a status code, never error or log text. At most 50 are kept and
-- target_failures_more counts the rest. A run's start resets both; null means the run was recorded before this column
-- existed (the admin dialog then says no details were recorded), [] means no target failed.
--
-- A Partial or Failed run can have no failed target at all (it lost jobs, or never started some tasks), so the run also
-- keeps three counts that say why: tasks_not_started (the run was cut short), jobs_unsaved and jobs_crashed (damaged
-- jobs). They are the tally the run already holds, previously only inside the error text.
--
-- Expand only: one nullable column and four columns with a default; nothing is rewritten.

-- +goose Up
ALTER TABLE source_runs
    ADD COLUMN target_failures jsonb,
    ADD COLUMN target_failures_more integer NOT NULL DEFAULT 0,
    ADD COLUMN tasks_not_started integer NOT NULL DEFAULT 0,
    ADD COLUMN jobs_unsaved integer NOT NULL DEFAULT 0,
    ADD COLUMN jobs_crashed integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT source_runs_target_failures_list CHECK (
        target_failures IS NULL
        OR (jsonb_typeof(target_failures) = 'array' AND jsonb_array_length(target_failures) <= 50)
    );

COMMENT ON COLUMN source_runs.target_failures IS
    'The failed targets of the last run: an array (at most 50) of {target, kind, status?, at}; null = recorded before '
    'v1-25; [] = none failed. Fixed kinds only, never error text.';
COMMENT ON COLUMN source_runs.target_failures_more IS 'Failed targets beyond the 50 kept in target_failures.';
COMMENT ON COLUMN source_runs.tasks_not_started IS 'Tasks of the last run that never started (the run was cut short).';
COMMENT ON COLUMN source_runs.jobs_unsaved IS 'Jobs of the last run that could not be stored.';
COMMENT ON COLUMN source_runs.jobs_crashed IS 'Jobs of the last run stored with unknown features.';

-- +goose Down
ALTER TABLE source_runs
    DROP CONSTRAINT source_runs_target_failures_list,
    DROP COLUMN jobs_crashed,
    DROP COLUMN jobs_unsaved,
    DROP COLUMN tasks_not_started,
    DROP COLUMN target_failures_more,
    DROP COLUMN target_failures;
