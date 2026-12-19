-- M36 -- the admin pending-changes overlay (v1-41): changes an admin makes on the website to which companies and
-- sources are read, held until the maintainer commits them to the data repo. The service applies them on top of the
-- active settings set (internal/settings/overlay.go) and deletes the ones the data repo now matches when a new set
-- is activated. The data repo stays the source of record.
--
-- updated_by is the admin's user id, with no foreign key on purpose: an override must outlive the admin account that
-- made it (a deleted admin must not silently undo a pending change, and the column is NOT NULL).
--
-- It also adds the run health the admin companies list reads: how many runs in a row failed to fetch a company
-- (fail_streak, reset by a successful fetch) and when the last failure was (last_failed_at). They are written by every
-- run that fetches the company, a one-company Check included, which never writes the source's source_runs row.
--
-- Expand only: two new tables and two defaulted columns.

-- +goose Up
CREATE TABLE company_overrides (
    source     text NOT NULL CHECK (char_length(source) BETWEEN 1 AND 32),
    board      text NOT NULL CHECK (char_length(board) BETWEEN 1 AND 100),
    name       text CHECK (name IS NULL OR char_length(name) BETWEEN 1 AND 200),
    enabled    boolean NOT NULL,
    updated_by uuid NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (source, board)
);

CREATE TABLE source_overrides (
    source     text PRIMARY KEY CHECK (char_length(source) BETWEEN 1 AND 32),
    enabled    boolean NOT NULL,
    updated_by uuid NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE companies
    ADD COLUMN fail_streak int NOT NULL DEFAULT 0 CHECK (fail_streak >= 0),
    ADD COLUMN last_failed_at timestamptz;

COMMENT ON COLUMN companies.fail_streak IS 'Runs in a row that failed to fetch this company; 0 after a successful fetch.';
COMMENT ON COLUMN companies.last_failed_at IS 'When a run last failed to fetch this company.';

COMMENT ON TABLE company_overrides IS
    'Pending admin change to one company target (source, board): enable, disable or add. Deleted once the data repo matches.';
COMMENT ON TABLE source_overrides IS
    'Pending admin change to one job site: switched on or off. Deleted once the data repo matches.';

-- +goose Down
ALTER TABLE companies DROP COLUMN last_failed_at, DROP COLUMN fail_streak;
DROP TABLE source_overrides;
DROP TABLE company_overrides;
