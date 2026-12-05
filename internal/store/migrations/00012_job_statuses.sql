-- v0-15: the seven application statuses (DECISIONS 2026-12-05). user_jobs.status stays unconstrained text
-- (see 00005): no CHECK is added here.

-- +goose Up
-- A job the user discarded used to be a non-empty discard_reason, whatever the status said.
UPDATE user_jobs SET status = 'discarded' WHERE discard_reason IS NOT NULL AND discard_reason <> '';
-- 'closed' (the old fifth board column) is now 'rejected'.
UPDATE user_jobs SET status = 'rejected' WHERE status = 'closed';

-- +goose Down
-- Lossy by design: the old code has no 'rejected' or 'discarded'. A discard keeps its reason (that was the old
-- marker); one without a reason loses its status.
UPDATE user_jobs SET status = 'closed' WHERE status = 'rejected';
UPDATE user_jobs SET status = NULL WHERE status = 'discarded';
