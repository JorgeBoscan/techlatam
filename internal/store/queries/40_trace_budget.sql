-- The monthly trace budget (v1-65): see internal/store/trace_grants.go and ARCHITECTURE §17.

-- name: GrantTraceRoot :one
-- One atomic grant: counts a root in the month and returns the new count, or no row once the month is at the cap
-- (the WHERE on the conflict update is what makes concurrent grants stop exactly at the cap).
INSERT INTO trace_budget (month, roots)
SELECT @month::date, 1
WHERE @cap::int > 0
ON CONFLICT (month) DO UPDATE SET roots = trace_budget.roots + 1
WHERE trace_budget.roots < @cap::int
RETURNING roots;

-- name: GrantTraceRootBlock :one
-- v1-76: one atomic grant of a whole block of roots, so a process asks the database once per block instead of once
-- per root. A block is given only when all of it fits under the cap (the same WHERE that makes concurrent grants stop
-- exactly at the cap), so the cap is never exceeded; with fewer than a block left no row comes back and the caller
-- takes the rest one at a time with GrantTraceRoot.
INSERT INTO trace_budget (month, roots)
SELECT @month::date, @block::int
WHERE @block::int <= @cap::int
ON CONFLICT (month) DO UPDATE SET roots = trace_budget.roots + @block::int
WHERE trace_budget.roots + @block::int <= @cap::int
RETURNING roots;
