-- The automatic cost pause (v1-39) and an account's own pause. See migration 00035 and ARCHITECTURE §16.

-- name: GetOpenCeilingTrip :one
-- The newest trip no admin has resumed, of any month: a trip holds across a month change until an admin resumes it.
SELECT month, tripped_at, spend_usd::float8 AS spend_usd, ceiling_usd::float8 AS ceiling_usd
FROM cost_ceiling_trips
WHERE resumed_at IS NULL
ORDER BY month DESC
LIMIT 1;

-- name: CeilingTripExistsForMonth :one
-- A month with a trip of its own, or in which an admin resumed a trip (of this month or an earlier one), is never
-- tripped again: the resume holds for the rest of the UTC month in which it happened. from_at and to_at are the
-- month's UTC bounds.
SELECT EXISTS (
    SELECT 1 FROM cost_ceiling_trips
    WHERE month = @month::date
       OR (resumed_at >= @from_at::timestamptz AND resumed_at < @to_at::timestamptz)
) AS found;

-- name: InsertCeilingTrip :execrows
-- One trip per month: a concurrent insert for the same month does nothing (0 rows).
INSERT INTO cost_ceiling_trips (month, spend_usd, ceiling_usd)
VALUES (@month::date, @spend_usd::float8, @ceiling_usd::float8)
ON CONFLICT (month) DO NOTHING;

-- name: ResumeCeilingTrip :one
-- Ends the open trip at @resumed_at (the service's clock, so the month of the resume is the one the check reads). No
-- open trip: no row.
UPDATE cost_ceiling_trips
SET resumed_at = @resumed_at::timestamptz, resumed_by = @admin_id
WHERE resumed_at IS NULL
RETURNING month, spend_usd::float8 AS spend_usd, ceiling_usd::float8 AS ceiling_usd;

-- name: SetOwnStatus :one
-- The owner's pause and resume: active to paused and back, never any other change. No row: the status was not
-- @from_status, so nothing changed.
UPDATE users SET status = @to_status
WHERE id = @id AND status = @from_status
RETURNING status;
