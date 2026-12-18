-- name: TakeRate :one
-- Adds the whole request (n units) to a window's counter while the window is under the cap, in one atomic statement:
-- the ON CONFLICT row lock serialises parallel takes on one window. The caller derives the exact grant from the
-- returned count: old = count - n, granted = min(n, cap - old). No row returned means the window is full and nothing
-- changed. The stored count may pass the cap by at most n - 1 on the take that crosses it (jobs only; calls take 1).
INSERT INTO rate_counters (kind, subject, user_id, window_start, count)
VALUES (@kind, @subject, @user_id, @window_start, @n::int)
ON CONFLICT (kind, subject, window_start) DO UPDATE
    SET count = rate_counters.count + EXCLUDED.count
    WHERE rate_counters.count < @cap::int
RETURNING count;

-- name: PurgeRateCounters :execrows
-- Removes the counters of windows that started before the cut-off; the daily ingest run calls it with now minus 48 h.
DELETE FROM rate_counters WHERE window_start < @before;
