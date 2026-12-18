-- M34 -- per-user MCP caps (v1-38): the same rate_counters table now also holds, for MCP, one row per user per window
-- (kinds mcp_user_calls and mcp_user_jobs, subject = the user id), and take_rate_pair takes from a token's row and its
-- user's row in one atomic call, so a request costs one database round trip however many budgets it passes.
--
-- The two rows are locked in one fixed order (token, then user) and the grant is the smallest of what was asked and what
-- each row has left, added to both rows: a refused or cut take never burns the other budget. Rows are created at zero,
-- so the count check now allows 0. The rows still hold only ids, a window start and a count; the daily purge already
-- removes them by window_start, and account deletion by the user_id cascade.
--
-- Expand only: two more kinds, count may be 0, one new function. 00033 is not edited.

-- +goose Up
ALTER TABLE rate_counters DROP CONSTRAINT rate_counters_kind_check;
ALTER TABLE rate_counters ADD CONSTRAINT rate_counters_kind_check
    CHECK (kind IN ('mcp_calls', 'mcp_jobs', 'api_calls', 'mcp_user_calls', 'mcp_user_jobs'));
ALTER TABLE rate_counters DROP CONSTRAINT rate_counters_count_check;
ALTER TABLE rate_counters ADD CONSTRAINT rate_counters_count_check CHECK (count >= 0);

COMMENT ON COLUMN rate_counters.subject IS
    'The api_tokens id for mcp_calls and mcp_jobs; the user id for api_calls, mcp_user_calls and mcp_user_jobs.';

-- +goose StatementBegin
CREATE FUNCTION take_rate_pair(
    p_token_kind text, p_token uuid, p_user_kind text, p_user uuid,
    p_window timestamptz, p_n integer, p_token_cap integer, p_user_cap integer
) RETURNS TABLE (granted integer, binding text)
LANGUAGE plpgsql AS $$
DECLARE
    v_token integer;
    v_user integer;
    v_token_left integer;
    v_user_left integer;
BEGIN
    INSERT INTO rate_counters (kind, subject, user_id, window_start, count)
    VALUES (p_token_kind, p_token, p_user, p_window, 0), (p_user_kind, p_user, p_user, p_window, 0)
    ON CONFLICT (kind, subject, window_start) DO NOTHING;

    SELECT c.count INTO v_token FROM rate_counters c
    WHERE c.kind = p_token_kind AND c.subject = p_token AND c.window_start = p_window FOR UPDATE;
    SELECT c.count INTO v_user FROM rate_counters c
    WHERE c.kind = p_user_kind AND c.subject = p_user AND c.window_start = p_window FOR UPDATE;

    v_token_left := greatest(p_token_cap - v_token, 0);
    v_user_left := greatest(p_user_cap - v_user, 0);
    granted := least(p_n, v_token_left, v_user_left);
    binding := CASE WHEN granted >= p_n THEN '' WHEN v_token_left <= v_user_left THEN 'token' ELSE 'user' END;

    IF granted > 0 THEN
        UPDATE rate_counters c SET count = c.count + granted
        WHERE c.window_start = p_window
          AND ((c.kind = p_token_kind AND c.subject = p_token) OR (c.kind = p_user_kind AND c.subject = p_user));
    END IF;

    RETURN NEXT;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION take_rate_pair(text, uuid, text, uuid, timestamptz, integer, integer, integer);
DELETE FROM rate_counters WHERE kind IN ('mcp_user_calls', 'mcp_user_jobs') OR count = 0;
ALTER TABLE rate_counters DROP CONSTRAINT rate_counters_count_check;
ALTER TABLE rate_counters ADD CONSTRAINT rate_counters_count_check CHECK (count > 0);
ALTER TABLE rate_counters DROP CONSTRAINT rate_counters_kind_check;
ALTER TABLE rate_counters ADD CONSTRAINT rate_counters_kind_check CHECK (kind IN ('mcp_calls', 'mcp_jobs', 'api_calls'));
COMMENT ON COLUMN rate_counters.subject IS 'The api_tokens id for the MCP kinds; the user id for api_calls.';
