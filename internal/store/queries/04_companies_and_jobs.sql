-- M4 — companies and jobs: job creation, company and ingest-run records, and
-- the job queries that apply the visibility rule below.

-- name: CreateJob :one
INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, url, status, first_seen_at;

-- ---------------------------------------------------------------------------
-- VISIBILITY (mission v0-09, FR-011). A job is offered to a reader only when
--
--     status = 'open' AND missed_runs = 0 AND skip_reason IS NULL
--
-- Every query that serves jobs to users, lists, searches, counts or
-- aggregates them must carry this predicate literally. The scan test
-- internal/store/visibility_test.go fails when a query that reads jobs lacks
-- `skip_reason IS NULL` and is not on its allowlist (ingest upkeep, admin).
-- ---------------------------------------------------------------------------

-- ---------------------------------------------------------------------------
-- Mission v0-02 (WP01 T003): the ingestion write path.
--
-- Two scoping rules run through everything below and are not stylistic:
--
--   * Scoped by SOURCE, so one source's run can never touch another
--     source's postings. That is what makes failure isolation possible
--     (FR-017).
--   * Scoped by COMPANY as well, so a company whose request failed cannot
--     affect a sibling company that answered. Without it, one permanently
--     wrong board identifier would stop its whole source closing anything,
--     for ever (FR-014; analysis finding A1). A null company means "the
--     whole source", which only a job board may use, because a board is one
--     target.
-- ---------------------------------------------------------------------------

-- UpsertJobByURL stores a posting, keyed by its link. url is UNIQUE, so a
-- conflict is the EXPECTED path for a posting seen before, not an error.
--
-- It also returns a closed posting to open and clears its closing moment:
-- because url is unique, a posting republished at the same link is the same
-- row, and without the reopen it would stay closed and invisible for ever
-- (FR-013 scenario 6; analysis finding A2).
--
-- The prior row is read in a CTE so the caller can tell an insert from an
-- update from a reopen, and compare the previous fingerprint: RETURNING on
-- an upsert sees only the new row.
-- name: UpsertJobByURL :one
WITH prior AS (
    SELECT j.url, j.status, j.content_hash
    FROM jobs AS j
    WHERE j.url = $5
),
upserted AS (
    INSERT INTO jobs (id, company_id, source, external_id, url, title, summary,
                      content_hash, posted_at, status, last_seen_at, missed_runs,
                      closed_at, skip_reason, settings_set_id, department, language, employer_id, location_text)
    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'open', now(), 0, NULL,
            sqlc.narg('skip_reason'), sqlc.narg('settings_set_id'),
            sqlc.narg('department'), sqlc.narg('language'), sqlc.narg('employer_id'), sqlc.narg('location_text'))
    ON CONFLICT (url) DO UPDATE
    SET title = EXCLUDED.title,
        summary = EXCLUDED.summary,
        content_hash = EXCLUDED.content_hash,
        posted_at = EXCLUDED.posted_at,
        -- v0-09: the settings verdict is rewritten with the posting, a null
        -- skip_reason being a real value (the job is no longer skipped).
        skip_reason = EXCLUDED.skip_reason,
        settings_set_id = EXCLUDED.settings_set_id,
        department = EXCLUDED.department,
        language = EXCLUDED.language,
        employer_id = EXCLUDED.employer_id,
        location_text = EXCLUDED.location_text,
        last_seen_at = now(),
        missed_runs = 0,
        status = 'open',
        closed_at = NULL
    RETURNING id, url, first_seen_at, last_seen_at
)
SELECT u.id, u.url, u.first_seen_at, u.last_seen_at,
       -- Cast explicitly so the generated contract is bool, not interface{}:
       -- WP08 branches on inserted and WP10 on reopened.
       (p.url IS NULL)::bool AS inserted,
       COALESCE(p.status = 'closed', false)::bool AS reopened,
       p.content_hash AS prior_content_hash
FROM upserted u
LEFT JOIN prior p ON p.url = u.url;

-- MarkJobSeen is the unchanged-posting path: it advances last_seen_at and
-- clears the miss count, and touches NOTHING else. Rewriting title, summary
-- or content_hash here would make "what changed today" unanswerable
-- (FR-010, NFR-009).
-- name: MarkJobSeen :exec
UPDATE jobs
SET last_seen_at = now(),
    missed_runs = 0
WHERE url = $1;

-- BumpMissedRuns increments the miss count for this target's open postings
-- that the source did not return. Call it only for a target whose reply
-- SUCCEEDED: absence computed from a failed reply closes postings that were
-- never taken down (FR-014).
-- name: BumpMissedRuns :exec
UPDATE jobs
SET missed_runs = missed_runs + 1
WHERE source = $1
  AND (sqlc.narg('company_id')::uuid IS NULL OR company_id = sqlc.narg('company_id')::uuid)
  AND status = 'open'
  AND NOT (url = ANY(sqlc.arg('seen_urls')::text[]));

-- CloseMissedJobs closes this target's postings that have now missed two
-- consecutive runs. One miss hides a posting (status stays open, missed_runs
-- is 1); the second closes it (FR-012, FR-013).
-- name: CloseMissedJobs :exec
UPDATE jobs
SET status = 'closed',
    closed_at = sqlc.arg('closed_at')
WHERE source = $1
  AND (sqlc.narg('company_id')::uuid IS NULL OR company_id = sqlc.narg('company_id')::uuid)
  AND status = 'open'
  AND missed_runs >= 2;

-- ListOpenJobURLsBySource is the set the miss computation subtracts the
-- returned URLs from.
-- name: ListOpenJobURLsBySource :many
SELECT url
FROM jobs
WHERE source = $1
  AND (sqlc.narg('company_id')::uuid IS NULL OR company_id = sqlc.narg('company_id')::uuid)
  AND status = 'open'
ORDER BY url;

-- GetJobForUpsertByURL is GetJobByURL with only the columns an upsert decides on: the title, the summary, the
-- application questions and the other text stay in the database (v1-76: an unchanged run read them for every job).
-- name: GetJobForUpsertByURL :one
SELECT id, company_id, source, url, content_hash, status, posted_at, skip_reason, settings_set_id
FROM jobs
WHERE url = $1;

-- GetJobByURL reads one posting by its identity.
-- name: GetJobByURL :one
SELECT id, company_id, source, external_id, url, title, summary, content_hash,
       status, posted_at, first_seen_at, last_seen_at, missed_runs, closed_at,
       skip_reason, settings_set_id, department, language, employer_id, location_text, application_questions_json
FROM jobs
WHERE url = $1;

-- UpsertCompany inserts or updates a company by its source and board. For
-- an ATS source, board is the company's board identifier; for a job board
-- it is the employer name as published (FR-008).
-- name: UpsertCompany :exec
INSERT INTO companies (id, name, source, board, status, discovered_via)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (source, board) DO UPDATE
SET name = EXCLUDED.name,
    -- status is a FORWARD-ONLY lifecycle: discovered -> active
    -- (ARCHITECTURE §6.2). An upsert must never walk it backwards, so a
    -- company that has actually been fetched keeps its 'active' even when a
    -- seed load re-asserts 'discovered'. Without this, a curated company
    -- read back as 'discovered' at the start of every run until that run
    -- re-fetched it, so the column lied between runs -- and the coverage
    -- page is the first thing that reads company status across runs.
    status = CASE WHEN companies.status = 'active'
                  THEN companies.status ELSE EXCLUDED.status END,
    -- Provenance is first-wins for the same reason: whatever discovered a
    -- company first is the truth, not whatever touched it most recently.
    discovered_via = COALESCE(companies.discovered_via, EXCLUDED.discovered_via);

-- MarkCompanyOK records that this company actually answered. 'active' must
-- mean "we have fetched this", never "it is in the curated file", or a dead
-- board identifier would look healthy (FR-001).
-- name: MarkCompanyOK :exec
UPDATE companies
SET status = 'active',
    last_ok_at = sqlc.arg('last_ok_at'),
    fail_streak = 0
WHERE source = $1 AND board = $2;

-- MarkCompanyFailed records that a run failed to fetch this company: one more run in a row (v1-41).
-- name: MarkCompanyFailed :exec
UPDATE companies
SET last_failed_at = sqlc.arg('failed_at'),
    fail_streak = fail_streak + 1
WHERE source = $1 AND board = $2;

-- UpsertJobFeatures writes the posting's attribution only. sources_json is
-- NOT NULL, so the database refuses a posting with no source object (C-007).
-- features_json, eligibility_json and rules_version are deliberately left
-- untouched: this is the write ingestion uses when no parser is configured
-- (the v0-02 behaviour), and what was stored earlier stays.
-- name: UpsertJobFeatures :exec
INSERT INTO job_features (job_id, sources_json)
VALUES ($1, $2)
ON CONFLICT (job_id) DO UPDATE
SET sources_json = EXCLUDED.sources_json;

-- UpsertJobFeaturesParsed writes everything one parse produced, together
-- with the source object (FR-012): sources_json is always written, and
-- parsed_at is set on every write (it is when the job was last parsed, not
-- when it was first stored). A null rules_version marks a job whose parse
-- crashed, so the next run reads it as out of date and retries it
-- (NFR-005, SC-003).
-- name: UpsertJobFeaturesParsed :exec
INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version, parsed_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (job_id) DO UPDATE
SET features_json = EXCLUDED.features_json,
    eligibility_json = EXCLUDED.eligibility_json,
    sources_json = EXCLUDED.sources_json,
    rules_version = EXCLUDED.rules_version,
    parsed_at = now();

-- GetJobRulesVersion reads the rule set version a job was last parsed with.
-- No row, or a null version, both mean "parse it again" (FR-014).
-- name: GetJobRulesVersion :one
SELECT rules_version
FROM job_features
WHERE job_id = $1;

-- CountUnresolvedPlaces adds one to each place's count (FR-016). The caller
-- passes each place once, already sorted: rows are locked in that order, so
-- two jobs writing the same places in parallel can never lock them in
-- opposite orders and deadlock. The ORDER BY keeps the insert order equal
-- to the array order.
-- name: CountUnresolvedPlaces :exec
INSERT INTO unknown_terms (term, kind, count, last_seen_at)
SELECT u.term, 'location', 1, now()
FROM unnest(sqlc.arg('places')::text[]) WITH ORDINALITY AS u (term, ord)
ORDER BY u.ord
ON CONFLICT (term, kind) DO UPDATE
SET count = unknown_terms.count + 1,
    last_seen_at = now();
