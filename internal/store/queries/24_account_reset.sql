-- v0-30 admin reset account. Deletes everything one account holds and puts its language and theme back to the
-- defaults; the users row, ai_usage (spend ledger) and admin_audit (append-only) are kept. A table with a foreign key
-- to users that is in neither list fails the inventory test in internal/account/reset_test.go. added_jobs is deleted by
-- DeleteAddedJobsForUser (21_added_jobs.sql, the only file F18 lets name it) in the same transaction.

-- name: ResetUserData :exec
WITH d1 AS (DELETE FROM profiles WHERE user_id = @id),
     d2 AS (DELETE FROM profile_history WHERE user_id = @id),
     d3 AS (DELETE FROM user_prefs WHERE user_id = @id),
     d4 AS (DELETE FROM consents WHERE user_id = @id),
     d5 AS (DELETE FROM user_jobs WHERE user_id = @id),
     d6 AS (DELETE FROM job_reports WHERE user_id = @id),
     d7 AS (DELETE FROM ai_rankings WHERE user_id = @id),
     d8 AS (DELETE FROM cv_contents WHERE user_id = @id),
     d9 AS (DELETE FROM tailorings WHERE user_id = @id),
     d10 AS (DELETE FROM service_reviews WHERE user_id = @id),
     d11 AS (DELETE FROM review_prompts WHERE user_id = @id),
     d12 AS (DELETE FROM oauth_requests WHERE user_id = @id),
     d13 AS (DELETE FROM api_tokens WHERE user_id = @id)
UPDATE users SET locale = DEFAULT, theme = DEFAULT WHERE users.id = @id;
