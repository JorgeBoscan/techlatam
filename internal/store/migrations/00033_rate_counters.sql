-- M33 -- rate_counters holds the fixed-window counters of the rate limits (v1-38): MCP tool calls and jobs per token,
-- website API calls per user. One row per (kind, subject, window start); the rows live as long as their window and the
-- daily ingest run purges the old ones.
--
-- It holds no request content: the token or user id, the window start and a count, nothing else. user_id makes account
-- deletion remove the rows with the account, so no keyed-hash pseudonym is needed (the rows never outlive the account).
--
-- Expand only: one new table.

-- +goose Up
CREATE TABLE rate_counters (
    kind text NOT NULL CHECK (kind IN ('mcp_calls', 'mcp_jobs', 'api_calls')),
    subject uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    window_start timestamptz NOT NULL,
    -- May pass the cap by n - 1 on the take that crosses it (jobs only; calls take 1): see the TakeRate query.
    count integer NOT NULL CHECK (count > 0),
    PRIMARY KEY (kind, subject, window_start)
);

COMMENT ON TABLE rate_counters IS
    'Fixed-window counters of the rate limits (v1-38). Holds ids, a window start and a count; no request content. '
    'Deleted with the account (cascade) and purged 48 h after the window by the daily ingest run.';
COMMENT ON COLUMN rate_counters.subject IS 'The api_tokens id for the MCP kinds; the user id for api_calls.';

CREATE INDEX rate_counters_window_start ON rate_counters (window_start);

-- +goose Down
DROP TABLE rate_counters;
