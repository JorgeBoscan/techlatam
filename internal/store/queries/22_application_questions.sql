-- Mission v0-22 (FR-004): the application questions a source published for a job, stored once when the job is
-- first seen. The value is a JSON array of {label, required}, already sanitized and limited by the source package.

-- SetJobApplicationQuestions stores the questions of one job.
-- name: SetJobApplicationQuestions :exec
UPDATE jobs SET application_questions_json = @questions::jsonb WHERE id = @id;
