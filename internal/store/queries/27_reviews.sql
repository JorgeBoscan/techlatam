-- Service reviews (F12, v1-01). One review per AI ranking, kept private: only the admin aggregate queries read across
-- users, and they select no user column. Months are UTC calendar months.

-- name: GetServiceReviewForRanking :one
-- The ranking, only when it is the caller's, with their review of it when there is one (stars, comment and updated_at
-- are NULL otherwise). month and created_at are what the "this month" rule reads.
SELECT r.id AS ranking_id, r.user_id, r.month, r.status, r.created_at,
       s.stars, s.comment, s.updated_at
FROM ai_rankings r
LEFT JOIN service_reviews s ON s.ai_ranking_id = r.id
WHERE r.id = sqlc.arg(ranking_id) AND r.user_id = sqlc.arg(user_id);

-- name: UpsertServiceReview :one
-- One review per ranking: a second PUT edits it.
INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, comment)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(ai_ranking_id), sqlc.arg(stars), sqlc.narg(comment))
ON CONFLICT (ai_ranking_id) DO UPDATE
SET stars = EXCLUDED.stars, comment = EXCLUDED.comment, updated_at = now()
RETURNING stars, comment, updated_at;

-- name: DismissReviewPrompt :exec
INSERT INTO review_prompts (user_id, ai_ranking_id, dismissed_at)
VALUES (sqlc.arg(user_id), sqlc.arg(ai_ranking_id), now())
ON CONFLICT (user_id, ai_ranking_id) DO UPDATE SET dismissed_at = EXCLUDED.dismissed_at;

-- name: GetReviewPromptDismissal :one
SELECT COALESCE(bool_or(dismissed_at IS NOT NULL), false)::bool AS dismissed
FROM review_prompts
WHERE user_id = sqlc.arg(user_id) AND ai_ranking_id = sqlc.arg(ai_ranking_id);

-- name: AdminReviewAggregates :one
-- The admin Service reviews page: all-time and this-month average and count, the share with a comment, and how many
-- reviews gave each number of stars. Aggregates only; no user column is read. Averages are 0 and the share is 0 when
-- there are no reviews.
SELECT count(*)::int AS all_count,
       COALESCE(avg(stars), 0)::float8 AS all_average,
       (count(*) FILTER (WHERE created_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'))::int
           AS month_count,
       COALESCE(avg(stars) FILTER (WHERE created_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'),
                0)::float8 AS month_average,
       COALESCE(100.0 * count(*) FILTER (WHERE btrim(comment) <> '') / NULLIF(count(*), 0), 0)::float8
           AS with_comment_pct,
       (count(*) FILTER (WHERE stars = 1))::int AS stars_1,
       (count(*) FILTER (WHERE stars = 2))::int AS stars_2,
       (count(*) FILTER (WHERE stars = 3))::int AS stars_3,
       (count(*) FILTER (WHERE stars = 4))::int AS stars_4,
       (count(*) FILTER (WHERE stars = 5))::int AS stars_5
FROM service_reviews;

-- name: AdminLatestReviewComments :many
-- The newest reviews that have a comment: stars, the comment and its date, never who wrote it.
SELECT stars, comment, updated_at
FROM service_reviews
WHERE btrim(comment) <> ''
ORDER BY updated_at DESC
LIMIT sqlc.arg(row_limit)::int;
