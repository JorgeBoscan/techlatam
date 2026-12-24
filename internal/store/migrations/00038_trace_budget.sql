-- M38 -- the monthly trace budget (v1-65): one row per UTC month counting the trace roots this environment granted
-- (ARCHITECTURE §17). The grant is one atomic upsert guarded by the cap, so concurrent Lambdas can never grant more
-- than the cap (X-Ray's free allowance is 100,000 recorded traces a month; infra/COSTS.md). The table holds a month
-- and a count: no user, request or trace data.
--
-- Expand only: a new table, nothing else changes.

-- +goose Up
CREATE TABLE trace_budget (
    month date PRIMARY KEY,
    roots integer NOT NULL CHECK (roots >= 0)
);

COMMENT ON TABLE trace_budget IS 'Trace roots granted in one UTC month; the cap is TRACE_MONTHLY_CAP.';
COMMENT ON COLUMN trace_budget.month IS 'First day of the UTC month.';

-- +goose Down
DROP TABLE trace_budget;
