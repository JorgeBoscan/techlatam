-- Queries of mission v0-20 (skills taxonomy and full ranking). No new table: the scorer's inputs are the user's
-- discards (user_jobs) and the skill terms the vocabulary does not know (unknown_terms).

-- CountDiscardsByReason is how many jobs the user discarded per reason, for personalization (FR-009). A
-- discard with no reason is left out: it maps to no component. Nothing is stored apart from user_jobs itself.
-- name: CountDiscardsByReason :many
SELECT discard_reason::text AS reason,
       count(*)::int AS discards
FROM user_jobs
WHERE user_id = $1
  AND status = 'discarded'
  AND discard_reason IS NOT NULL
GROUP BY discard_reason;

-- CountUnknownSkillTerms adds one to each skill term's count (FR-002), like CountUnresolvedPlaces: the caller
-- passes each term once, already sorted, so rows are locked in one order and two jobs writing the same terms in
-- parallel can never deadlock. The ORDER BY keeps the insert order equal to the array order.
-- name: CountUnknownSkillTerms :exec
INSERT INTO unknown_terms (term, kind, count, last_seen_at)
SELECT u.term, 'skill', 1, now()
FROM unnest(sqlc.arg('terms')::text[]) WITH ORDINALITY AS u (term, ord)
ORDER BY u.ord
ON CONFLICT (term, kind) DO UPDATE
SET count = unknown_terms.count + 1,
    last_seen_at = now();
