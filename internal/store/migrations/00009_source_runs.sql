-- M9 — the per-source ingestion run record (ARCHITECTURE §6.2; mission
-- v0-02 data-model.md, "source_runs").
--
-- Expand only: nothing existing is altered or dropped (C-010). This is the
-- single additive migration mission v0-02 takes the project's migration
-- lock for.

-- +goose Up
CREATE TABLE source_runs (
    -- The source key is the natural primary key: one row per source, four
    -- in steady state. A run cannot create a second row for one source.
    source text PRIMARY KEY,
    started_at timestamptz NOT NULL,
    -- Null while in flight. A non-null started_at with a null finished_at
    -- is how a crashed run is recognised.
    finished_at timestamptz,
    outcome text NOT NULL CHECK (outcome IN ('ok', 'failed', 'partial')),
    error text,
    returned int NOT NULL DEFAULT 0,
    stored int NOT NULL DEFAULT 0,
    updated int NOT NULL DEFAULT 0,
    rejected int NOT NULL DEFAULT 0,

    -- A failure with no reason is the state that makes a decaying source
    -- invisible, which is the failure mode FR-016 exists to prevent. The
    -- database refuses it, so no caller can forget.
    CONSTRAINT source_runs_failure_has_reason CHECK (
        (outcome = 'ok' AND error IS NULL)
        OR (outcome <> 'ok' AND error IS NOT NULL)
    )
);

COMMENT ON TABLE source_runs IS
    'One row per source (ARCHITECTURE §6.2): its last run, outcome, failure '
    'text and counts, so a run can resume and a decaying source is visible '
    'without reading logs. Four rows in steady state.';

COMMENT ON COLUMN source_runs.outcome IS
    'ok | failed | partial. partial is a source some of whose replies '
    'failed: a job board whose first pages succeeded and a later page did '
    'not, or an ATS where some companies answered and others did not. It '
    'describes the source''s record and must not suppress closure for the '
    'targets that answered (FR-014).';

-- UpsertCompany in queries/04_companies_and_jobs.sql needs a conflict
-- target: a company is identified by its source and its board. For an ATS
-- source, board is the company's board identifier; for a job board it is
-- the employer name as published, which is how a board-derived employer
-- stays one row per employer without being canonicalised (FR-008, C-011).
CREATE UNIQUE INDEX companies_source_board_idx ON companies (source, board);

-- +goose Down
DROP INDEX companies_source_board_idx;
DROP TABLE source_runs;
