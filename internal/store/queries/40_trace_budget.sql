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
