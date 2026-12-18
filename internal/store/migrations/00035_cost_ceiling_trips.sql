-- M35 -- the automatic cost pause (v1-39): one row per UTC month in which the month's spend (AWS Budgets actual plus the
-- AI ledger) reached the configured cost ceiling. A row with resumed_at NULL is an open trip: every API and MCP
-- instance reads it and pauses the service until an admin resumes (ARCHITECTURE §16 "Spend ceiling"). A row with
-- resumed_at set means the month was resumed: no second trip is recorded for it. The primary key on month is what
-- keeps one trip per month under concurrent checks (INSERT ... ON CONFLICT DO NOTHING).
--
-- resumed_by is ON DELETE SET NULL (an admin's account may be deleted later), so the pair is not required to be
-- both-null; the check only forbids a resumer without a resume time.
--
-- numeric(12,4) holds up to US$99,999,999.9999 (about 10^8), far above any ceiling; a larger spend would fail the
-- insert (logged as an error, never as a pause).
--
-- Expand only: a new table, nothing else changes.

-- +goose Up
CREATE TABLE cost_ceiling_trips (
    month       date PRIMARY KEY,
    tripped_at  timestamptz NOT NULL DEFAULT now(),
    spend_usd   numeric(12,4) NOT NULL CHECK (spend_usd >= 0),
    ceiling_usd numeric(12,4) NOT NULL CHECK (ceiling_usd > 0),
    resumed_at  timestamptz,
    resumed_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    CHECK (resumed_by IS NULL OR resumed_at IS NOT NULL)
);

COMMENT ON TABLE cost_ceiling_trips IS
    'One row per UTC month whose spend reached the cost ceiling. resumed_at NULL = open trip = the service is paused.';
COMMENT ON COLUMN cost_ceiling_trips.month IS 'First day of the UTC month of the trip.';

-- +goose Down
DROP TABLE cost_ceiling_trips;
